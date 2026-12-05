package ta

import (
	"math"
	"testing"
)

// Every expected value below is worked by hand; the arithmetic is in the
// comments so a reviewer can check it without a reference implementation.

const eps = 1e-3

func near(t *testing.T, name string, got []float64, want []float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: len %d, want %d", name, len(got), len(want))
	}
	for i := range want {
		if math.IsNaN(want[i]) {
			if !math.IsNaN(got[i]) {
				t.Errorf("%s[%d] = %v, want NaN (warm-up)", name, i, got[i])
			}
			continue
		}
		if math.IsNaN(got[i]) || math.Abs(got[i]-want[i]) > eps {
			t.Errorf("%s[%d] = %v, want %v", name, i, got[i], want[i])
		}
	}
}

var n = math.NaN()

// sample bars (H, L, C, V):
//
//	0: 10  8  9  100
//	1: 11  9 10  200
//	2: 12  9 11  300
//	3: 12 10 10  400
//	4: 11  9  9  500
func sample() []Bar {
	rows := [][4]float64{{10, 8, 9, 100}, {11, 9, 10, 200}, {12, 9, 11, 300}, {12, 10, 10, 400}, {11, 9, 9, 500}}
	out := make([]Bar, len(rows))
	for i, r := range rows {
		out[i] = Bar{Time: "d", High: r[0], Low: r[1], Close: r[2], Volume: r[3]}
	}
	return out
}

func TestSMA(t *testing.T) {
	near(t, "SMA3", SMA([]float64{1, 2, 3, 4, 5}, 3), []float64{n, n, 2, 3, 4})
}

func TestSMASkipsWarmupNaNs(t *testing.T) {
	near(t, "SMA2", SMA([]float64{n, n, 2, 4, 6}, 2), []float64{n, n, n, 3, 5})
}

func TestEMA(t *testing.T) {
	// alpha = 2/(3+1) = 0.5; seed = (1+2+3)/3 = 2; then 0.5*4+0.5*2 = 3; 0.5*5+0.5*3 = 4.
	near(t, "EMA3", EMA([]float64{1, 2, 3, 4, 5}, 3), []float64{n, n, 2, 3, 4})
}

func TestWMA(t *testing.T) {
	// (1*1+2*2+3*3)/6 = 14/6; (2*1+3*2+4*3)/6 = 20/6.
	near(t, "WMA3", WMA([]float64{1, 2, 3, 4}, 3), []float64{n, n, 14.0 / 6, 20.0 / 6})
}

func TestBollingerClassicExample(t *testing.T) {
	// 2,4,4,4,5,5,7,9: mean 5, population sd 2 => bands 1 and 9 at k=2.
	x := []float64{2, 4, 4, 4, 5, 5, 7, 9}
	mid, up, lo := Bollinger(x, 8, 2)
	if mid[7] != 5 || math.Abs(up[7]-9) > eps || math.Abs(lo[7]-1) > eps {
		t.Fatalf("BB = %v/%v/%v, want 5/9/1", mid[7], up[7], lo[7])
	}
	if !math.IsNaN(mid[6]) {
		t.Fatalf("BB mid[6] should be warm-up")
	}
}

func TestRSIWilder(t *testing.T) {
	// changes +1 +1 -1 +1 +1, n=3.
	// seed: gain 2/3, loss 1/3 -> RS 2 -> 66.667
	// next +1: gain (2/3*2+1)/3 = 7/9, loss (1/3*2)/3 = 2/9 -> RS 3.5 -> 77.778
	// next +1: gain (7/9*2+1)/3 = 23/27, loss (2/9*2)/3 = 4/27 -> RS 5.75 -> 85.185
	near(t, "RSI3", RSI([]float64{1, 2, 3, 2, 3, 4}, 3), []float64{n, n, n, 66.667, 77.778, 85.185})
}

func TestRSIFlatIsNeutral(t *testing.T) {
	got := RSI([]float64{5, 5, 5, 5}, 2)
	if got[3] != 50 {
		t.Fatalf("flat RSI = %v, want 50", got[3])
	}
}

func TestMACD(t *testing.T) {
	// x = 1,2,4,8,16; fast 2 (alpha 2/3), slow 3 (alpha 1/2), signal 2.
	// EMA2: 1.5, 2/3*4+1/3*1.5 = 3.16667, 2/3*8+1/3*3.16667 = 6.38889, 2/3*16+1/3*6.38889 = 12.79630
	// EMA3: 7/3 = 2.33333, 0.5*8+0.5*2.33333 = 5.16667, 0.5*16+0.5*5.16667 = 10.58333
	// line: 0.83333, 1.22222, 2.21296
	// signal: seed (0.83333+1.22222)/2 = 1.02778; 2/3*2.21296+1/3*1.02778 = 1.81790
	// hist: 0.19444, 0.39506
	line, sig, hist := MACD([]float64{1, 2, 4, 8, 16}, 2, 3, 2)
	near(t, "MACD", line, []float64{n, n, 0.83333, 1.22222, 2.21296})
	near(t, "signal", sig, []float64{n, n, n, 1.02778, 1.81790})
	near(t, "hist", hist, []float64{n, n, n, 0.19444, 0.39506})
}

func TestStochasticAndWilliams(t *testing.T) {
	b := sample()[:4]
	// idx2: HH 12, LL 8 -> (11-8)/4 = 75; idx3: HH 12, LL 9 -> (10-9)/3 = 33.333; %D(2) = 54.167
	k, d := Stochastic(b, 3, 1, 2)
	near(t, "%K", k, []float64{n, n, 75, 33.333})
	near(t, "%D", d, []float64{n, n, n, 54.167})
	// %R: (12-11)/4 * -100 = -25; (12-10)/3 * -100 = -66.667
	near(t, "%R", WilliamsR(b, 3), []float64{n, n, -25, -66.667})
}

func TestTrueRangeAndATR(t *testing.T) {
	b := sample()
	// TR: 2; max(2,|11-9|,|9-9|) = 2; max(3,|12-10|,|9-10|) = 3; max(2,1,1) = 2; max(2,|11-10|,|9-10|) = 2
	near(t, "TR", TrueRange(b), []float64{2, 2, 3, 2, 2})
	// ATR(2): seed mean(TR1,TR2) = 2.5; (2.5*1+2)/2 = 2.25; (2.25+2)/2 = 2.125
	near(t, "ATR2", ATR(b, 2), []float64{n, n, 2.5, 2.25, 2.125})
}

func TestADX(t *testing.T) {
	b := sample()
	// +DM: 0,1,1,0,0  -DM: 0,0,0,0,1
	// i=2: sTR 5, s+ 2, s- 0 -> +DI 40, -DI 0, DX 100
	// i=3: sTR 5-2.5+2 = 4.5, s+ 2-1 = 1 -> +DI 22.222, DX 100
	// i=4: sTR 4.5-2.25+2 = 4.25, s+ 0.5, s- 1 -> +DI 11.765, -DI 23.529, DX 33.333
	// ADX(2): seed (100+100)/2 = 100 at i=3; (100+33.333)/2 = 66.667 at i=4
	adx, p, m := ADX(b, 2)
	near(t, "+DI", p, []float64{n, n, 40, 22.222, 11.765})
	near(t, "-DI", m, []float64{n, n, 0, 0, 23.529})
	near(t, "ADX", adx, []float64{n, n, n, 100, 66.667})
}

func TestOBV(t *testing.T) {
	// closes 9,10,11,10,9 vol 100..500: 0, +200, +300, -400, -500
	near(t, "OBV", OBV(sample()), []float64{0, 200, 500, 100, -400})
}

func TestRollingVWAP(t *testing.T) {
	// TP: 9, 10, 10.6667, 10.6667
	// idx1: (9*100 + 10*200)/300 = 9.6667; idx2: (10*200 + 10.6667*300)/500 = 10.4
	near(t, "VWAP2", RollingVWAP(sample()[:3], 2), []float64{n, 9.6667, 10.4})
}

func TestCCI(t *testing.T) {
	// TP 9, 10, 10.6667: mean 9.8889, mean deviation (0.8889+0.1111+0.7778)/3 = 0.59259
	// CCI = (10.6667-9.8889)/(0.015*0.59259) = 87.5
	near(t, "CCI3", CCI(sample()[:3], 3), []float64{n, n, 87.5})
}

func TestROCAndMomentum(t *testing.T) {
	near(t, "ROC1", ROC([]float64{10, 11, 12}, 1), []float64{n, 10, 9.0909})
	near(t, "MOM1", Momentum([]float64{10, 11, 12}, 1), []float64{n, 1, 1})
}

func TestMFI(t *testing.T) {
	// bars (H,L,C,V): (10,8,9,100) (11,9,10,200) (12,9,11,300) (12,9,9,400)
	// TP: 9, 10, 10.6667, 10
	// idx3, n=2: j=2 up -> +10.6667*300 = 3200; j=3 down -> -10*400 = 4000
	// MFI = 100 - 100/(1+3200/4000) = 44.444
	b := sample()[:4]
	b[3] = Bar{High: 12, Low: 9, Close: 9, Volume: 400}
	got := MFI(b, 2)
	near(t, "MFI2", got, []float64{n, n, 100, 44.444})
}

func TestDonchian(t *testing.T) {
	u, m, l := Donchian(sample()[:3], 3)
	near(t, "upper", u, []float64{n, n, 12})
	near(t, "mid", m, []float64{n, n, 10})
	near(t, "lower", l, []float64{n, n, 8})
}

func TestKeltner(t *testing.T) {
	// EMA2 of closes 9,10,11,10,9: seed 9.5, 2/3*11+1/3*9.5 = 10.5, 2/3*10+1/3*10.5 = 10.1667, 2/3*9+1/3*10.1667 = 9.3889
	// ATR2: -, -, 2.5, 2.25, 2.125; mult 2
	mid, up, lo := Keltner(sample(), 2, 2, 2)
	near(t, "mid", mid, []float64{n, 9.5, 10.5, 10.1667, 9.3889})
	near(t, "upper", up, []float64{n, n, 15.5, 14.6667, 13.6389})
	near(t, "lower", lo, []float64{n, n, 5.5, 5.6667, 5.1389})
}

func TestParabolicSARUptrend(t *testing.T) {
	b := []Bar{{High: 10, Low: 9, Close: 9.5}, {High: 11, Low: 10, Close: 10.5}, {High: 12, Low: 11, Close: 11.5}, {High: 13, Low: 12, Close: 12.5}}
	// i1: 9+0.02*(10-9) = 9.02, capped by low0 9 -> 9; ep 11, af 0.04
	// i2: 9+0.04*(11-9) = 9.08, capped by low0 9 -> 9; ep 12, af 0.06
	// i3: 9+0.06*(12-9) = 9.18, below low1/low2 -> 9.18
	near(t, "SAR", ParabolicSAR(b, 0.02, 0.2), []float64{n, 9, 9, 9.18})
}

func TestParabolicSARReverses(t *testing.T) {
	b := []Bar{{High: 10, Low: 9, Close: 9.5}, {High: 11, Low: 10, Close: 10.5}, {High: 10, Low: 8, Close: 8.5}}
	// i2: sar 9 + 0.04*(11-9) = 9.08 -> capped 9; low 8 < 9 => reverse to the extreme point 11
	got := ParabolicSAR(b, 0.02, 0.2)
	if got[2] != 11 {
		t.Fatalf("SAR after reversal = %v, want 11", got[2])
	}
}

func TestIchimoku(t *testing.T) {
	ic := IchimokuCloud(sample(), 2, 3, 4, 1)
	// tenkan idx1: (11+8)/2 = 9.5; kijun idx2: (12+8)/2 = 10; span A idx2: ((12+9)/2 + 10)/2 = 10.25
	// span B idx3: (12+8)/2 = 10; chikou idx0 = close1 = 10
	if ic.Tenkan[1] != 9.5 || ic.Kijun[2] != 10 || ic.SpanA[2] != 10.25 || ic.SpanB[3] != 10 || ic.Chikou[0] != 10 {
		t.Fatalf("ichimoku = %+v", ic)
	}
	if !math.IsNaN(ic.Chikou[4]) {
		t.Fatalf("chikou beyond the series must be NaN")
	}
}
