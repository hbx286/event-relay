package model

import "testing"

func TestDeliveryStatusTransitions(t *testing.T) {
	statuses := []DeliveryStatus{DeliveryPending, DeliveryProcessing, DeliveryRetrying, DeliverySuccess, DeliveryFailed}
	want := map[DeliveryStatus]map[DeliveryStatus]bool{
		DeliveryPending:    {DeliveryProcessing: true},
		DeliveryProcessing: {DeliveryRetrying: true, DeliverySuccess: true, DeliveryFailed: true},
		DeliveryRetrying:   {DeliveryProcessing: true},
		DeliverySuccess:    {},
		DeliveryFailed:     {},
	}
	for _, from := range statuses {
		for _, to := range statuses {
			t.Run(string(from)+"_to_"+string(to), func(t *testing.T) {
				if got := from.CanTransitionTo(to); got != want[from][to] {
					t.Fatalf("CanTransitionTo(%s, %s) = %v, want %v", from, to, got, want[from][to])
				}
			})
		}
	}
}
