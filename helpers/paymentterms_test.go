package helpers_test

import (
	"testing"

	"github.com/malikabdulaziz/tmn-backend/helpers"
	"github.com/stretchr/testify/assert"
)

func TestNormalizePaymentTerms_OneTrimmedTermPerLine(t *testing.T) {
	assert.Equal(t, "50% Down Payment\n50% Final Payment",
		helpers.NormalizePaymentTerms("  50% Down Payment \r\n\n\t50% Final Payment  \n"))
	assert.Equal(t, "", helpers.NormalizePaymentTerms(" \n \r\n "))
}
