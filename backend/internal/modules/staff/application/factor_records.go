package application

type LockFactorResult struct {
	Secret      []byte
	LastCounter int64
	Recovery    [][]byte
}
