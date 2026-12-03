package importer

import (
	"encoding/xml"
	"strings"
)

// xnode adalah pohon XML generik yang menjaga urutan elemen anak. Dipakai
// untuk membaca document.xml Word (paragraf, tabel, run, rumus) sesuai
// urutan aslinya.
type xnode struct {
	XMLName xml.Name
	Attrs   []xml.Attr `xml:",any,attr"`
	Nodes   []xnode    `xml:",any"`
	Text    string     `xml:",chardata"`
}

// Namespace OOXML dikenali dari potongan URI supaya varian Transitional
// dan Strict sama-sama terbaca.
func (n *xnode) isW() bool { return strings.Contains(n.XMLName.Space, "wordprocessingml") }
func (n *xnode) isM() bool { return strings.Contains(n.XMLName.Space, "/math") }

// is mencocokkan nama lokal elemen pada namespace Word (w:).
func (n *xnode) is(local string) bool { return n.isW() && n.XMLName.Local == local }

// isMath mencocokkan nama lokal elemen pada namespace rumus (m:).
func (n *xnode) isMath(local string) bool { return n.isM() && n.XMLName.Local == local }

// attr mengambil nilai atribut berdasarkan nama lokal, tanpa melihat namespace.
func (n *xnode) attr(local string) (string, bool) {
	for _, a := range n.Attrs {
		if a.Name.Local == local {
			return a.Value, true
		}
	}
	return "", false
}

// child mengembalikan anak langsung pertama dengan nama lokal tertentu.
func (n *xnode) child(local string) *xnode {
	for i := range n.Nodes {
		if n.Nodes[i].XMLName.Local == local {
			return &n.Nodes[i]
		}
	}
	return nil
}

// find mencari keturunan pertama (kedalaman-dulu) dengan nama lokal tertentu.
func (n *xnode) find(local string) *xnode {
	for i := range n.Nodes {
		c := &n.Nodes[i]
		if c.XMLName.Local == local {
			return c
		}
		if f := c.find(local); f != nil {
			return f
		}
	}
	return nil
}

// val mengambil atribut val dari anak dengan nama lokal tertentu (pola
// <w:b w:val="0"/>, <m:chr m:val="∑"/>). ok=false bila anak tidak ada.
func (n *xnode) val(local string) (string, bool) {
	c := n.child(local)
	if c == nil {
		return "", false
	}
	v, _ := c.attr("val")
	return v, true
}

// on menilai properti boolean Word: ada tanpa val, atau val selain 0/false/off.
func (n *xnode) on(local string) bool {
	v, ok := n.val(local)
	if !ok {
		return false
	}
	switch strings.ToLower(v) {
	case "0", "false", "off", "none":
		return false
	}
	return true
}
