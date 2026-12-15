// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"crypto/md5"
	"embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"coursehub/internal/core"
)

//go:embed font_map_table.json
var fontMapFS embed.FS

// FontDecoder 学习通加密字体解码（移植自 cxsecret_font.py，hash 算法与 fontTools 一致）。
type FontDecoder struct {
	hashToChar map[string]string // 字形hash→真实字符
	glyphHash  map[string]string // uniXXXX→字形hash
	available  bool
}

var kxRadicals = "⼀⼁⼂⼃⼄⼅⼆⼇⼈⼉⼊⼋⼌⼍⼎⼏⼐⼑⼒⼓⼔⼕⼖⼗⼘⼙⼚⼛⼜⼝⼞⼟⼠⼡⼢⼣⼤⼥⼦⼧⼨⼩⼪⼫⼬⼭⼮⼯⼰⼱⼲⼳⼴⼵⼶⼷⼸⼹⼺⼻⼼⼽⼾⼿⽀⽁⽂⽃⽄⽅⽆⽇⽈⽉⽊⽋⽌⽍⽎⽏⽐⽑⽒⽓⽔⽕⽖⽗⽘⽙⽚⽛⽜⽝⽞⽟⽠⽡⽢⽣⽤⽥⽦⽧⽨⽩⽪⽫⽬⽭⽮⽯⽰⽱⽲⽳⽴⽵⽶⽷⽸⽹⽺⽻⽼⽽⽾⽿⾀⾁⾂⾃⾄⾅⾆⾇⾈⾉⾊⾋⾌⾍⾎⾏⾐⾑⾒⾓⾔⾕⾖⾗⾘⾙⾚⾛⾜⾝⾞⾟⾠⾡⾢⾣⾤⾥⾦⾧⾨⾩⾪⾫⾬⾭⾮⾯⾰⾱⾲⾳⾴⾵⾶⾷⾸⾹⾺⾻⾼髙⾽⾾⾿⿀⿁⿂⿃⿄⿅⿆⿇⿈⿉⿊⿋⿌⿍⿎⿏⿐⿑⿒⿓⿔⿕⺠⻬⻩⻢⻜⻅⺟⻓"
var kxChars = "一丨丶丿乙亅二亠人儿入八冂冖冫几凵刀力勹匕匚匸十卜卩厂厶又口囗土士夂夊夕大女子宀寸小尢尸屮山巛工己巾干幺广廴廾弋弓彐彡彳心戈戶手支攴文斗斤方无日曰月木欠止歹殳毋比毛氏气水火爪父爻爿片牙牛犬玄玉瓜瓦甘生用田疋疒癶白皮皿目矛矢石示禸禾穴立竹米糸缶网羊羽老而耒耳聿肉臣自至臼舌舛舟艮色艸虍虫血行衣襾見角言谷豆豕豸貝赤走足身車辛辰辵邑酉采里金長門阜隶隹雨青非面革韋韭音頁風飛食首香馬骨高高髟鬥鬯鬲鬼魚鳥鹵鹿麥麻黃黍黑黹黽鼎鼓鼠鼻齊齒龍龜龠民齐黄马飞见母长"

var styleRe = regexp.MustCompile(`(?s)<style[^>]*id=["']cxSecretStyle["'][^>]*>(.*?)</style>`)
var b64Re = regexp.MustCompile(`base64,([\w\W]+?)['\")]`)

func NewFontDecoder(html string) *FontDecoder {
	d := &FontDecoder{hashToChar: map[string]string{}, glyphHash: map[string]string{}}
	// 加载映射表：glyph 名 → hash，反转为 hash → 字符
	if raw, err := fontMapFS.ReadFile("font_map_table.json"); err == nil {
		for k, v := range core.JObj(core.Parse(string(raw))) {
			ch := glyphToChar(k)
			if ch != "" {
				d.hashToChar[fmt.Sprint(v)] = ch
			}
		}
	}
	if sm := styleRe.FindStringSubmatch(html); len(sm) > 1 {
		if bm := b64Re.FindStringSubmatch(sm[1]); len(bm) > 1 {
			if ttf, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(bm[1]), "")); err == nil {
				d.parseTTF(ttf)
			}
		}
	}
	d.available = len(d.glyphHash) > 0 && len(d.hashToChar) > 0
	return d
}

func glyphToChar(g string) string {
	if strings.HasPrefix(g, "uni") {
		if n, err := strconv.ParseUint(g[3:], 16, 32); err == nil && n > 0 {
			return string(rune(n))
		}
	}
	if len([]rune(g)) == 1 {
		return g
	}
	return ""
}

func (d *FontDecoder) Available() bool { return d.available }

func (d *FontDecoder) Decode(text string) string {
	if !d.available {
		return text
	}
	var sb strings.Builder
	for _, r := range text {
		glyph := "uni" + strings.ToUpper(strconv.FormatInt(int64(r), 16))
		real := ""
		if h := d.glyphHash[glyph]; h != "" {
			real = d.hashToChar[h]
		}
		if real != "" {
			sb.WriteString(real)
		} else {
			sb.WriteRune(r)
		}
	}
	out := sb.String()
	var fin strings.Builder
	// 修复：IndexRune 返回字节索引，而 CJK 部首是 3 字节 UTF-8；必须按 rune 下标映射，
	// 否则从第 2 个部首起全部错位（题库题干解码错误 → 查不到答案）。
	rad := []rune(kxRadicals)
	chars := []rune(kxChars)
	for _, r := range out {
		mapped := false
		for i, x := range rad {
			if x == r {
				if i < len(chars) {
					fin.WriteRune(chars[i])
					mapped = true
				}
				break
			}
		}
		if !mapped {
			fin.WriteRune(r)
		}
	}
	return fin.String()
}

// ---- TTF 解析 ----
func (d *FontDecoder) parseTTF(b []byte) {
	u16 := func(i int) uint16 {
		if i < 0 || i+1 >= len(b) {
			return 0
		}
		return binary.BigEndian.Uint16(b[i:])
	}
	i16 := func(i int) int16 { return int16(u16(i)) }
	u32 := func(i int) uint32 {
		if i < 0 || i+3 >= len(b) {
			return 0
		}
		return binary.BigEndian.Uint32(b[i:])
	}
	tables := map[string][2]int{}
	n := int(u16(4))
	for i := 0; i < n; i++ {
		off := 12 + i*16
		if off+15 >= len(b) {
			break
		}
		tag := string(b[off : off+4])
		tables[tag] = [2]int{int(u32(off + 8)), int(u32(off + 12))}
	}
	head, loca, glyf, cmap, maxp := tables["head"], tables["loca"], tables["glyf"], tables["cmap"], tables["maxp"]
	if head[1] == 0 && cmap[1] == 0 {
		return
	}
	idxFmt := int(i16(head[0] + 50))
	cpGid := parseCmap(b, cmap[0], u16, u32, i16)
	gidName := map[int]string{}
	for cp, gid := range cpGid {
		gidName[gid] = "uni" + strings.ToUpper(strconv.FormatInt(int64(cp), 16))
	}
	nGlyphs := int(u16(maxp[0] + 4))
	for gid := 0; gid < nGlyphs; gid++ {
		name := gidName[gid]
		if name == "" {
			continue
		}
		start, end := locaOff(u16, u32, loca[0], gid, idxFmt), locaOff(u16, u32, loca[0], gid+1, idxFmt)
		if end <= start {
			continue
		}
		h := glyphHash(b, glyf[0]+start, u16, i16)
		if h != "" {
			d.glyphHash[name] = h
		}
	}
}

func locaOff(u16 func(int) uint16, u32 func(int) uint32, loca, gid, fmt int) int {
	if fmt == 0 {
		return int(u16(loca+gid*2)) * 2
	}
	return int(u32(loca + gid*4))
}

func parseCmap(b []byte, off int, u16 func(int) uint16, u32 func(int) uint32, i16 func(int) int16) map[int]int {
	out := map[int]int{}
	n := int(u16(off + 2))
	best := -1
	for i := 0; i < n; i++ {
		p, e, o := int(u16(off+4+i*8)), int(u16(off+6+i*8)), int(u32(off+8+i*8))
		f := int(u16(off + o))
		if f == 12 && p == 3 && e == 10 {
			parseCmap12(b, off+o, out, u32)
			return out
		}
		if f == 4 && (p == 3 || p == 0) {
			if p == 3 && e == 1 {
				best = off + o
				break
			}
			if best < 0 {
				best = off + o
			}
		}
	}
	if best >= 0 {
		seg2 := int(u16(best + 6))
		seg := seg2 / 2
		endBase, startBase := best+14, best+14+seg2+2
		deltaBase, rangeBase := startBase+seg2, startBase+seg2*2
		for i := 0; i < seg; i++ {
			end, start := int(u16(endBase+i*2)), int(u16(startBase+i*2))
			delta, ro := int(i16(best+0)), 0 // placeholder
			_ = delta
			_ = ro
			delta = int(int16(u16(deltaBase + i*2)))
			ro = int(u16(rangeBase + i*2))
			if start > end {
				continue
			}
			for c := start; c <= end && c != 0xFFFF; c++ {
				var gid int
				if ro == 0 {
					gid = (c + delta) & 0xFFFF
				} else {
					addr := rangeBase + i*2 + ro + (c-start)*2
					g := int(u16(addr))
					if g != 0 {
						gid = (g + delta) & 0xFFFF
					}
				}
				if gid > 0 {
					out[c] = gid
				}
			}
		}
	}
	return out
}

func parseCmap12(b []byte, off int, out map[int]int, u32 func(int) uint32) {
	n := int(u32(off + 12))
	for i := 0; i < n; i++ {
		p := off + 16 + i*12
		start, end, gid := int(u32(p)), int(u32(p+4)), int(u32(p+8))
		for c := start; c <= end && c-start < 65535; c++ {
			out[c] = gid + (c - start)
		}
	}
}

// glyphHash 计算字形轮廓 hash（与 fontTools hash_glyph 完全一致）。
func glyphHash(b []byte, off int, u16 func(int) uint16, i16 func(int) int16) string {
	contours := int(i16(off))
	if contours <= 0 {
		return ""
	}
	endPts := make([]int, contours)
	maxEnd := 0
	for i := 0; i < contours; i++ {
		endPts[i] = int(u16(off + 10 + i*2))
		if endPts[i] > maxEnd {
			maxEnd = endPts[i]
		}
	}
	nPts := maxEnd + 1
	il := off + 10 + contours*2
	instrLen := int(u16(il))
	flagOff := il + 2 + instrLen
	flags := make([]int, nPts)
	p := flagOff
	// TTF 来自题目页 base64（服务端可控），畸形/截断数据不能 panic 刷课 goroutine。
	// 每处读 b[p]/i16(p) 前校验边界，不足即返回空 hash（该 glyph 判为不可解析）。
	for i := 0; i < nPts; {
		if p >= len(b) {
			return ""
		}
		f := int(b[p])
		p++
		flags[i] = f
		i++
		if f&0x08 != 0 {
			if p >= len(b) {
				return ""
			}
			rep := int(b[p])
			p++
			for r := 0; r < rep && i < nPts; r++ {
				flags[i] = f
				i++
			}
		}
	}
	xs, ys := make([]int, nPts), make([]int, nPts)
	x := 0
	for i := 0; i < nPts; i++ {
		f := flags[i]
		if f&0x02 != 0 {
			if p >= len(b) {
				return ""
			}
			dx := int(b[p])
			p++
			if f&0x10 != 0 {
				x += dx
			} else {
				x -= dx
			}
		} else if f&0x10 == 0 {
			if p+1 >= len(b) {
				return ""
			}
			x += int(i16(p))
			p += 2
		}
		xs[i] = x
	}
	y := 0 // 独立变量累加（关键！不能用 x）
	for i := 0; i < nPts; i++ {
		f := flags[i]
		if f&0x04 != 0 {
			if p >= len(b) {
				return ""
			}
			dy := int(b[p])
			p++
			if f&0x20 != 0 {
				y += dy
			} else {
				y -= dy
			}
		} else if f&0x20 == 0 {
			if p+1 >= len(b) {
				return ""
			}
			y += int(i16(p))
			p += 2
		}
		ys[i] = y
	}
	var sb strings.Builder
	last := 0
	for c := 0; c < contours; c++ {
		for j := last; j <= endPts[c] && j < nPts; j++ {
			sb.WriteString(strconv.Itoa(xs[j]))
			sb.WriteString(strconv.Itoa(ys[j]))
			sb.WriteString(strconv.Itoa(flags[j] & 1))
		}
		last = endPts[c] + 1
	}
	sum := md5.Sum([]byte(sb.String()))
	return hex.EncodeToString(sum[:])
}
