package domain

// DevCustomer is the fixed customer used by the local stage-1 API.
// It is a development stand-in and is not authentication.
type DevCustomer struct {
	ID   int64
	Name string
}

// DevCustomerID is the only customer id the local API accepts.
const DevCustomerID int64 = 1

func SampleDevCustomer() DevCustomer {
	return DevCustomer{ID: DevCustomerID, Name: "dev-customer"}
}
