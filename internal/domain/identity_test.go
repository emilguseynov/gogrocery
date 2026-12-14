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

func TestSampleDevOperator(t *testing.T) {
	operator := SampleDevOperator()
	if operator.ID != DevOperatorID || operator.ID <= 0 {
		t.Fatalf("id: %+v", operator)
	}
	if operator.ID == DevCustomerID || operator.ID == DevEmployeeID {
		t.Fatalf("operator id %d is shared with another development identity", operator.ID)
	}
	if operator.Name != "dev-operator" {
		t.Fatalf("name: got %q", operator.Name)
	}
}
