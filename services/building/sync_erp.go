package building

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/malikabdulaziz/tmn-backend/models"
	"github.com/malikabdulaziz/tmn-backend/services/erp"
	"github.com/sirupsen/logrus"
)

// ERPSource is what the building sync reads from ERP.
type ERPSource interface {
	FetchBuildings() ([]erp.ERPBuilding, error)
	FetchAcquisitions() ([]erp.ERPAcquisition, error)
}

// syncOutcome is what happened to one ERP building in a sync run.
type syncOutcome int

const (
	syncUnchanged syncOutcome = iota
	syncCreated
	syncUpdated
)

// SyncFromERP makes ERP the source of the buildings table again.
//
// Every column ERP holds is written from it: identity, location, classification,
// competitors, audience and photos, with building_status taken from the project's
// latest Acquisition. A building ERP knows and this database does not is created.
//
// What ERP does not hold is left alone: sellable, connectivity, resource_type, the
// project link (project_id) and photos uploaded here, which live in their own table.
//
// Each building is written in its own transaction, so one bad row cannot abort the
// rest -- in Postgres a failed statement poisons the whole transaction it is in. A
// building whose ERP values match what is stored is not written at all, so
// updated_at keeps meaning "this building last changed", and each field that does
// change is recorded in the building's history with source "sync".
func (service *ServiceBuildingImpl) SyncFromERP(ctx context.Context) error {
	service.Logger.Info("Starting building sync from ERP")

	erpBuildings, err := service.ERPClient.FetchBuildings()
	if err != nil {
		service.Logger.WithError(err).Error("Failed to fetch buildings from ERP")

		return err
	}

	// Without acquisitions every building_status would be blanked, so a failed
	// fetch stops the run rather than writing half the picture.
	acquisitions, err := service.ERPClient.FetchAcquisitions()
	if err != nil {
		service.Logger.WithError(err).Error("Failed to fetch acquisitions from ERP")

		return err
	}

	service.Logger.WithFields(logrus.Fields{
		"buildings":    len(erpBuildings),
		"acquisitions": len(acquisitions),
	}).Info("Fetched buildings and acquisitions from ERP")

	groups, duplicates := groupERPBuildings(erpBuildings)
	if duplicates > 0 {
		service.Logger.WithField("duplicates", duplicates).
			Warn("ERP returned more than one record for the same building_id")
	}

	states := latestWorkflowStates(acquisitions)
	now := time.Now().Format(time.RFC3339)

	var created, updated, unchanged, skipped, failed int

	for _, candidates := range groups {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		for i := range candidates {
			trimERPBuilding(&candidates[i])
		}
		if candidates[0].BuildingId == "" {
			skipped++

			continue
		}

		outcome, err := service.syncOneBuilding(ctx, candidates, states, now)
		if err != nil {
			service.Logger.WithFields(logrus.Fields{
				"building_id":   candidates[0].BuildingId,
				"building_name": candidates[0].BuildingName,
				"error":         err.Error(),
			}).Error("Failed to sync building from ERP")
			failed++

			continue
		}

		switch outcome {
		case syncCreated:
			created++
		case syncUpdated:
			updated++
		default:
			unchanged++
		}
	}

	service.Logger.WithFields(logrus.Fields{
		"created":   created,
		"updated":   updated,
		"unchanged": unchanged,
		"skipped":   skipped,
		"failed":    failed,
		"total":     len(groups),
	}).Info("Building sync completed")

	return nil
}

// syncOneBuilding creates or updates one building from ERP, in its own transaction.
// candidates are ERP's records for one building_id -- usually one; see
// groupERPBuildings for why there can be more.
func (service *ServiceBuildingImpl) syncOneBuilding(ctx context.Context, candidates []erp.ERPBuilding, states map[string]string, now string) (outcome syncOutcome, err error) {
	tx, err := service.DB.Begin()
	if err != nil {
		return syncUnchanged, err
	}

	defer func() {
		if err != nil {
			_ = tx.Rollback()

			return
		}
		err = tx.Commit()
	}()

	existing, err := service.RepositoryBuildingInterface.FindByExternalId(ctx, tx, candidates[0].BuildingId)
	if errors.Is(err, sql.ErrNoRows) {
		record := candidates[0]
		building := applyERPBuilding(models.Building{}, record, states[record.BuildingProject])
		building.SyncedAt = now

		created, err := service.RepositoryBuildingInterface.Create(ctx, tx, building)
		if err != nil {
			return syncUnchanged, err
		}

		err = service.RepositoryBuildingInterface.RecordChanges(ctx, tx,
			[]models.BuildingChange{CreationChange(created, Actor{}, models.BuildingSourceSync, "")})

		return syncCreated, err
	}
	if err != nil {
		return syncUnchanged, err
	}

	record := pickERPRecord(candidates, existing)
	next := applyERPBuilding(existing, record, states[record.BuildingProject])
	changes := DiffBuildings(existing, next, Actor{}, models.BuildingSourceSync, "")
	if len(changes) == 0 && sameImages(existing.Images, next.Images) &&
		existing.LcdPresenceStatus == next.LcdPresenceStatus {
		return syncUnchanged, nil
	}

	next.SyncedAt = now
	if _, err = service.RepositoryBuildingInterface.UpdateFromSync(ctx, tx, next); err != nil {
		return syncUnchanged, err
	}

	if len(changes) > 0 {
		if err = service.RepositoryBuildingInterface.RecordChanges(ctx, tx, changes); err != nil {
			return syncUnchanged, err
		}
	}

	return syncUpdated, nil
}

// applyERPBuilding returns base with every ERP-owned column replaced by the ERP
// record's value. Columns ERP does not hold -- id, sellable, connectivity,
// resource_type, the project link -- are carried over from base untouched.
//
// Latitude and longitude are only replaced when ERP sends a non-zero value: ERP
// holds 0 for buildings nobody has placed, and writing that would take a building
// that is on the map off it.
func applyERPBuilding(base models.Building, record erp.ERPBuilding, workflowState string) models.Building {
	next := base

	next.ExternalBuildingId = record.BuildingId
	next.IrisCode = record.IrisCode
	next.Name = record.BuildingName
	next.ProjectName = record.BuildingProject
	next.Audience = record.AudienceActual
	next.Impression = record.AudienceProjection
	next.CbdArea = record.CbdArea
	next.Subdistrict = record.Subdistrict
	next.Citytown = record.Citytown
	next.Province = record.Province
	next.GradeResource = record.GradeResource
	next.BuildingType = CanonicalizeBuildingType(record.BuildingType)
	next.CompletionYear = record.CompletionYear

	if record.Latitude != 0 {
		next.Latitude = record.Latitude
	}
	if record.Longitude != 0 {
		next.Longitude = record.Longitude
	}

	next.BuildingStatus = workflowState
	next.CompetitorPresence = record.CompetitorPresence != 0
	next.CompetitorLocation = next.CompetitorPresence
	next.CompetitorExclusive = record.CompetitorExclusive != 0
	next.LcdPresenceStatus = calculateLcdPresenceStatus(next.CompetitorPresence, next.CompetitorExclusive, workflowState)
	next.Images = erpImages(record)

	return next
}

// erpTimestampLayout is how Frappe writes `modified`.
const erpTimestampLayout = "2006-01-02 15:04:05.999999"

// latestWorkflowStates maps each building project to the workflow_state of its most
// recently modified Acquisition, which is what a building's building_status is.
//
// A project has several acquisitions over time; the newest one is its current
// state. A record whose `modified` cannot be read counts as older than any that
// can, and ties keep ERP's order, so the same input always gives the same answer.
func latestWorkflowStates(acquisitions []erp.ERPAcquisition) map[string]string {
	type dated struct {
		project string
		state   string
		at      time.Time
		ok      bool
	}

	rows := make([]dated, 0, len(acquisitions))
	for _, acquisition := range acquisitions {
		project := strings.TrimSpace(acquisition.BuildingProject)
		if project == "" {
			continue
		}

		at, err := time.Parse(erpTimestampLayout, strings.TrimSpace(acquisition.Modified))
		rows = append(rows, dated{
			project: project,
			state:   strings.TrimSpace(acquisition.WorkflowState),
			at:      at,
			ok:      err == nil,
		})
	}

	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].ok != rows[j].ok {
			return rows[i].ok
		}

		return rows[i].at.After(rows[j].at)
	})

	states := make(map[string]string, len(rows))
	for _, row := range rows {
		if _, seen := states[row.project]; !seen {
			states[row.project] = row.state
		}
	}

	return states
}
