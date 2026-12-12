package domain

type ReviewAccess struct{ Protected, Self bool }

func (r ReviewAccess) LockApplicant() bool { return r.Protected && !r.Self }
