package platform

import (
	"fmt"
	"os"
	"testing"
)

func TestFontDecodeHash(t *testing.T) {
	raw, err := os.ReadFile("../../web-data/font-sample.html")
	if err != nil {
		t.Skip("no font sample")
	}
	d := NewFontDecoder(string(raw))
	fmt.Println("available:", d.Available(), "glyphs:", len(d.glyphHash), "map:", len(d.hashToChar))
	if h := d.glyphHash["uni6137"]; h != "1e0991cc90e0bd4a0eaa08f0720b95de" {
		t.Errorf("hash mismatch: got %s", h)
	}
	fmt.Println("decode:", d.Decode("懨要是做什么工恴"))
}
