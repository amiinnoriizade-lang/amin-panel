package reseller

import (
	"errors"
	"math"
)

const oneGB int64 = 1024 * 1024 * 1024

var (
	ErrInvalidQuota = errors.New("quota must be a non-negative byte count")
	ErrBelowMinimum = errors.New("quota is below the reseller minimum")
	ErrUnlimitedAccount = errors.New("a limited account cannot be changed into an unlimited account")
	ErrInsufficientBalance = errors.New("reseller traffic balance is insufficient")
)

type Profile struct {
	AllowanceBytes int64
	SpentBytes int64
	Unlimited bool
	MinCreateGB int64
	MinAddGB int64
}

type Input struct {
	Create bool
	Delete bool
	OldTotal int64
	NewTotal int64
	OldCharged int64
	Consumed int64
}

type Quote struct {
	DeltaBytes int64
	RefundBytes int64
	NewChargedBytes int64
	NewSpentBytes int64
}

func GBToBytes(gb int64) int64 {
	if gb <= 0 { return 0 }
	if gb > math.MaxInt64/oneGB { return math.MaxInt64 }
	return gb*oneGB
}

func AvailableBytes(p Profile) int64 {
	if p.Unlimited { return math.MaxInt64 }
	spent:=p.SpentBytes
	if spent<0 { spent=0 }
	if p.AllowanceBytes<=spent { return 0 }
	return p.AllowanceBytes-spent
}

// BuildQuote is pure: callers can reserve its delta in one store transaction before
// asking the VPN engine to mutate a client. All inputs and outputs are bytes.
func BuildQuote(p Profile,in Input)(Quote,error){
	if in.OldTotal<0||in.NewTotal<0||in.OldCharged<0||in.Consumed<0||p.AllowanceBytes<0||p.SpentBytes<0||p.MinCreateGB<0||p.MinAddGB<0 {
		return Quote{},ErrInvalidQuota
	}
	var q Quote
	switch {
	case in.Delete:
		charge:=in.OldCharged-in.Consumed
		if charge<0 { charge=0 }
		q.RefundBytes=charge
		q.NewChargedBytes=0
		q.DeltaBytes=-charge
	case in.Create:
		if in.NewTotal==0&&!p.Unlimited { return Quote{},ErrUnlimitedAccount }
		if in.NewTotal>0&&in.NewTotal<GBToBytes(p.MinCreateGB) { return Quote{},ErrBelowMinimum }
		q.NewChargedBytes=in.NewTotal
		q.DeltaBytes=in.NewTotal
	default:
		if in.NewTotal==0&&in.OldCharged>0 { return Quote{},ErrUnlimitedAccount }
		if in.NewTotal>in.OldTotal {
			delta:=in.NewTotal-in.OldTotal
			if delta<GBToBytes(p.MinAddGB) { return Quote{},ErrBelowMinimum }
			q.DeltaBytes=delta
			q.NewChargedBytes=in.OldCharged+delta
		} else if in.NewTotal<in.OldTotal {
			newCharge:=in.NewTotal
			if in.Consumed>newCharge { newCharge=in.Consumed }
			refund:=in.OldCharged-newCharge
			if refund<0 { refund=0 }
			q.RefundBytes=refund
			q.DeltaBytes=-refund
			q.NewChargedBytes=newCharge
		} else {
			q.NewChargedBytes=in.OldCharged
		}
	}
	if q.DeltaBytes>0&&!p.Unlimited&&q.DeltaBytes>AvailableBytes(p) { return Quote{},ErrInsufficientBalance }
	if q.DeltaBytes>0&&p.SpentBytes>math.MaxInt64-q.DeltaBytes { return Quote{},ErrInvalidQuota }
	spent:=p.SpentBytes+q.DeltaBytes
	if spent<0 { spent=0 }
	q.NewSpentBytes=spent
	return q,nil
}
