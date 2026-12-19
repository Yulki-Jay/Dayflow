package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"testing"
)

func TestMaskBeforeRecording(t *testing.T) {
	c := defaults()
	c.Shield = true
	c.MaskTerms = "confidential"
	im := image.NewRGBA(image.Rect(0, 0, 300, 100))
	draw.Draw(im, im.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	original, e := scaledJPEG(im, 300)
	check(t, e)
	b, title, e := c.mask(original, "Confidential material", inspection{OK: true, Lines: []textLine{{"password: data", 20, 20, 100, 50}, {"hello", 205, 10, 280, 40}}})
	check(t, e)
	if title == "Confidential material" || bytes.Equal(b, original) {
		t.Fatal("unmasked")
	}
	result, e := jpeg.Decode(bytes.NewReader(b))
	check(t, e)
	red, _, _, _ := result.At(60, 35).RGBA()
	white, _, _, _ := result.At(250, 30).RGBA()
	if red > 12000 || white < 60000 {
		t.Fatal(red, white)
	}
	if b, _, e = c.mask(original, "title", inspection{}); e == nil || b != nil {
		t.Fatal("failed open")
	}
}
func TestBrowserPrivacy(t *testing.T) {
	c := defaults()
	c.Domains = "example.test"
	c.BlockedSites = []string{"bankingAndFinance"}
	if !c.filterBrowser("msedge") || c.filterBrowser("Code") || !c.blocked("login.chase.com") || !c.blocked("mail.example.test") || c.blocked("notexample.test") || c.blocked("chase.com.other.test") {
		t.Fatal(c)
	}
}
