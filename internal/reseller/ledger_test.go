package reseller

import (
	"errors"
	"math"
	"testing"
)

func TestBuildQuote(t *testing.T){
	gb:=oneGB
	tests:=[]struct{name string;p Profile;in Input;wantDelta,wantCharge,wantSpent int64;wantErr error}{
		{"create debits quota",Profile{AllowanceBytes:5*gb,SpentBytes:gb},Input{Create:true,NewTotal:2*gb},2*gb,2*gb,3*gb,nil},
		{"topup debits only difference",Profile{AllowanceBytes:5*gb,SpentBytes:gb},Input{OldTotal:gb,NewTotal:3*gb,OldCharged:gb},2*gb,3*gb,3*gb,nil},
		{"deduct refunds only unused",Profile{AllowanceBytes:5*gb,SpentBytes:3*gb},Input{OldTotal:3*gb,NewTotal:gb,OldCharged:3*gb,Consumed:2*gb},-gb,2*gb,2*gb,nil},
		{"delete refunds unused",Profile{AllowanceBytes:5*gb,SpentBytes:3*gb},Input{Delete:true,OldCharged:3*gb,Consumed:gb},-2*gb,0,gb,nil},
		{"limited reseller cannot create unlimited",Profile{AllowanceBytes:5*gb},Input{Create:true,NewTotal:0},0,0,0,ErrUnlimitedAccount},
		{"limited account cannot become unlimited",Profile{Unlimited:true},Input{OldTotal:gb,NewTotal:0,OldCharged:gb},0,0,0,ErrUnlimitedAccount},
		{"insufficient balance",Profile{AllowanceBytes:gb,SpentBytes:gb},Input{Create:true,NewTotal:gb},0,0,0,ErrInsufficientBalance},
		{"create minimum",Profile{AllowanceBytes:5*gb,MinCreateGB:2},Input{Create:true,NewTotal:gb},0,0,0,ErrBelowMinimum},
		{"topup minimum",Profile{AllowanceBytes:5*gb,MinAddGB:2},Input{OldTotal:gb,NewTotal:2*gb,OldCharged:gb},0,0,0,ErrBelowMinimum},
		{"negative quota rejected",Profile{Unlimited:true},Input{Create:true,NewTotal:-1},0,0,0,ErrInvalidQuota},
		{"unlimited still accrues spent",Profile{Unlimited:true,SpentBytes:2*gb},Input{Create:true,NewTotal:gb},gb,gb,3*gb,nil},
	}
	for _,tt:=range tests{t.Run(tt.name,func(t *testing.T){q,err:=BuildQuote(tt.p,tt.in);if !errors.Is(err,tt.wantErr){t.Fatalf("err=%v want %v",err,tt.wantErr)};if err==nil&&(q.DeltaBytes!=tt.wantDelta||q.NewChargedBytes!=tt.wantCharge||q.NewSpentBytes!=tt.wantSpent){t.Fatalf("quote=%+v",q)}})}
}

func TestAvailableBytesClampsSpent(t *testing.T){
	if got:=AvailableBytes(Profile{AllowanceBytes:10,SpentBytes:-3});got!=10{t.Fatalf("available=%d",got)}
	if got:=AvailableBytes(Profile{AllowanceBytes:10,SpentBytes:20});got!=0{t.Fatalf("available=%d",got)}
	if got:=AvailableBytes(Profile{Unlimited:true});got!=math.MaxInt64{t.Fatalf("unlimited available=%d",got)}
}

func TestGBToBytesSaturates(t *testing.T){
	if got:=GBToBytes(math.MaxInt64);got!=math.MaxInt64{t.Fatalf("got=%d",got)}
}
