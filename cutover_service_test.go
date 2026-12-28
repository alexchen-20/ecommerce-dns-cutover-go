package main

import "testing"

func TestOrderDecisionProducesCustomerVisibleState(t *testing.T) {
	tests := []struct {
		name, state, wantReceipt, wantUpdate string
	}{
		{"fulfilled checkout", "fulfilled", "receipt:order-7:fulfilled", "order order-7 is fulfilled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := fulfill(Order{ID: "order-7", Customer: "customer-1", State: "checked_out"})
			if o.State != tt.state || receipt(o) != tt.wantReceipt || customerUpdate(o) != tt.wantUpdate {
				t.Fatalf("got state=%q receipt=%q update=%q", o.State, receipt(o), customerUpdate(o))
			}
		})
	}
}
