package domain

import "testing"

func TestSampleDevEmployee(t *testing.T) {
	employee := SampleDevEmployee()
	if employee.ID != DevEmployeeID || employee.ID <= 0 || employee.ID == DevCustomerID {
		t.Fatalf("id: %+v", employee)
	}
	if employee.Name != "dev-employee" {
		t.Fatalf("name: got %q", employee.Name)
	}
	// Downtown Market. This employee cannot start another store's order.
	if employee.StoreID != 1 {
		t.Fatalf("store: got %d, want 1", employee.StoreID)
	}
}
