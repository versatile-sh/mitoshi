package card

import (
	"image/color"
	"math"
)

type icon int

const (
	iconCheck icon = iota
	iconCross
	iconSlash
	iconClock
	iconSpin
	iconBranch
	iconPull
	iconMerge
	iconAlert
)

func (c *canvas) ring(cx, cy, r, thick float64, ink color.RGBA) {
	c.shape(cx-r-thick, cy-r-thick, cx+r+thick, cy+r+thick, ink, func(x, y float64) float64 {
		return math.Abs(math.Hypot(x-cx, y-cy)-r) - thick/2
	})
}

func (kind icon) edges() (left, top, bottom float64) {
	switch kind {
	case iconCheck:
		return 1.2, 2.4, 13.8
	case iconCross:
		return 1.8, 1.8, 14.2
	case iconAlert:
		return 0.8, 1.6, 14.2
	case iconPull, iconMerge:
		return 1.2, 1.5, 14.1
	}
	return 1, 1, 15
}

func (c *canvas) icon(kind icon, x, y, size, thick float64, ink color.RGBA) {
	k := size / 16
	at := func(px, py float64) (float64, float64) { return x + px*k, y + py*k }
	dots := func(r float64, places ...point) {
		for _, p := range places {
			cx, cy := at(p.x, p.y)
			c.ring(cx, cy, r*k, thick, ink)
		}
	}
	switch kind {
	case iconCheck:
		c.stroke([][]point{{{2.4, 8.7}, {6.3, 12.6}, {13.6, 3.6}}}, x, y, k, thick, ink)
	case iconCross:
		c.stroke([][]point{{{3, 3}, {13, 13}}, {{13, 3}, {3, 13}}}, x, y, k, thick, ink)
	case iconSlash:
		cx, cy := at(8, 8)
		c.ring(cx, cy, 5.8*k, thick, ink)
		c.stroke([][]point{{{4.1, 11.9}, {11.9, 4.1}}}, x, y, k, thick, ink)
	case iconClock:
		cx, cy := at(8, 8)
		c.ring(cx, cy, 5.8*k, thick, ink)
		c.stroke([][]point{{{8, 4.8}, {8, 8.2}, {10.2, 9.6}}}, x, y, k, thick, ink)
	case iconSpin:
		cx, cy := at(8, 8)
		dim := ink
		dim.R, dim.G, dim.B = ink.R/4, ink.G/4, ink.B/4
		c.ring(cx, cy, 5.8*k, thick, dim)
		var arc []point
		for a := -math.Pi / 2; a <= 0.01; a += math.Pi / 24 {
			arc = append(arc, point{8 + 5.8*math.Cos(a), 8 + 5.8*math.Sin(a)})
		}
		c.stroke([][]point{arc}, x, y, k, thick, ink)
	case iconBranch:
		dots(1.5, point{4.5, 3.5}, point{4.5, 12.5}, point{11.5, 5.5})
		c.stroke([][]point{{{4.5, 5}, {4.5, 11}}, bend(point{11.5, 7}, point{11.5, 9.5}, point{4.5, 8.5}, point{4.5, 11})}, x, y, k, thick, ink)
	case iconPull:
		thick *= 0.72
		dots(1.8, point{3.9, 4.2}, point{3.9, 11.4}, point{12, 11.4})
		turn := append([]point{{8, 4.2}}, bend(point{9.4, 4.2}, point{10.9, 4.2}, point{12, 5.3}, point{12, 6.8})...)
		c.stroke([][]point{{{3.9, 6}, {3.9, 9.6}}, append(turn, point{12, 9.6}), {{9.9, 2.4}, {8, 4.2}, {9.9, 6}}}, x, y, k, thick, ink)
	case iconMerge:
		thick *= 0.72
		dots(1.8, point{3.9, 4.2}, point{3.9, 11.4}, point{12, 8.4})
		c.stroke([][]point{{{3.9, 6}, {3.9, 9.6}}, bend(point{3.9, 6}, point{4.4, 7.8}, point{6.4, 8.4}, point{10.2, 8.4})}, x, y, k, thick, ink)
	case iconAlert:
		c.stroke([][]point{{{8, 2.8}, {14, 13}, {2, 13}, {8, 2.8}}, {{8, 6.6}, {8, 9.2}}, {{8, 11.2}, {8, 11.21}}}, x, y, k, thick, ink)
	}
}

func bend(a, b, c, d point) (line []point) {
	const steps = 32
	for i := range steps + 1 {
		line = append(line, cubic(a, b, c, d, float64(i)/steps))
	}
	return line
}

func cubic(a, b, c, d point, t float64) point {
	u := 1 - t
	k0, k1, k2, k3 := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
	return point{k0*a.x + k1*b.x + k2*c.x + k3*d.x, k0*a.y + k1*b.y + k2*c.y + k3*d.y}
}

const wordPath = "M260 294L260 166Q260 145 250 133Q240 121 222 121Q211 121 203 127Q194 132 189 141Q185 151 185 163L162 148Q162 126 172 109Q183 92 201 82Q218 73 240 73Q277 73 296 95Q315 117 315 152L315 294L260 294M0 294L0 78L48 78L48 150L55 150L55 294L0 294M130 294L130 166Q130 145 120 133Q110 121 92 121Q75 121 65 133Q55 145 55 163L32 147Q32 126 43 109Q53 92 71 83Q89 73 111 73Q137 73 153 84Q169 94 177 112Q185 130 185 152L185 294L130 294M359 48L359 0L414 0L414 48L359 48M359 294L359 78L414 78L414 294L359 294M592 294Q569 298 548 298Q526 297 509 290Q492 283 484 267Q476 252 475 237Q475 222 475 202L475 18L529 18L529 199Q529 212 529 222Q530 232 534 238Q541 249 557 250Q572 251 592 249L592 294M438 120L438 78L592 78L592 120L438 120M725 300Q693 300 668 285Q643 271 630 245Q616 219 616 186Q616 152 630 127Q644 101 669 86Q693 72 725 72Q758 72 782 87Q807 101 821 127Q835 153 835 186Q835 220 821 245Q807 271 782 286Q758 300 725 300M725 249Q751 249 764 232Q777 214 777 186Q777 157 764 140Q751 123 725 123Q707 123 696 131Q685 139 679 153Q674 167 674 186Q674 215 687 232Q700 249 725 249M952 300Q911 300 886 282Q861 263 855 229L911 221Q914 236 926 245Q938 253 956 253Q970 253 978 248Q986 242 986 232Q986 225 983 221Q980 217 969 214Q958 210 934 204Q908 197 892 188Q876 180 869 168Q862 157 862 140Q862 119 873 104Q884 89 903 80Q922 72 948 72Q974 72 993 80Q1013 88 1025 102Q1037 116 1040 136L984 146Q983 134 974 127Q965 120 950 119Q935 118 925 123Q916 128 916 137Q916 143 920 147Q924 150 936 154Q949 158 974 165Q999 171 1013 180Q1028 188 1035 200Q1042 212 1042 229Q1042 262 1018 281Q994 300 952 300M1222 294L1222 192Q1222 185 1221 173Q1220 162 1216 150Q1212 138 1202 131Q1193 123 1175 123Q1168 123 1160 125Q1152 127 1145 134Q1138 140 1134 152Q1129 164 1129 184L1098 170Q1098 144 1108 122Q1119 99 1140 85Q1161 72 1192 72Q1218 72 1234 80Q1250 89 1259 102Q1268 115 1271 130Q1275 144 1276 156Q1277 167 1277 173L1277 294L1222 294M1074 294L1074 6L1122 6L1122 154L1129 154L1129 294L1074 294M1321 48L1321 0L1376 0L1376 48L1321 48M1321 294L1321 78L1376 78L1376 294L1321 294"
