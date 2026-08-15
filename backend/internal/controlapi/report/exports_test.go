package report

import "testing"

func TestFinancialMetrics(t *testing.T) {
	profit, epc, cvr, roi := financialMetrics("30", "10", 100, 5)
	if profit != "20.000000" || epc != "0.300000" || cvr != "0.050000" || roi != "2.000000" {
		t.Fatalf("%s %s %s %s", profit, epc, cvr, roi)
	}
}
