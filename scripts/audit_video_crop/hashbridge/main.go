// hashbridge lets the offline crop experiment call production hash/match functions.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"io"
	"os"

	video "github.com/vedantadhobley/found-footy/internal/domain/video"
)

// main bounds raw frame input and delegates all Hamming decisions to domain code.
func main() {
	mode := flag.String("mode", "compare", "hash or compare")
	w := flag.Int("width", 640, "raw grayscale width")
	h := flag.Int("height", 360, "raw grayscale height")
	flag.Parse()
	if *mode == "hash" {
		if *w < 9 || *w > 640 || *h < 8 || *h > 1280 {
			panic("invalid frame bounds")
		}
		var hashes []uint64
		buf := make([]byte, *w**h)
		for {
			_, err := io.ReadFull(os.Stdin, buf)
			if err == io.EOF {
				break
			}
			if err != nil {
				panic(err)
			}
			if len(hashes) >= 900 {
				panic("frame limit exceeded")
			}
			hashes = append(hashes, video.DHash(&image.Gray{Pix: buf, Stride: *w, Rect: image.Rect(0, 0, *w, *h)}))
		}
		if err := json.NewEncoder(os.Stdout).Encode(hashes); err != nil {
			panic(err)
		}
		return
	}
	if *mode != "compare" {
		panic("invalid mode")
	}
	var in struct{ A, B []uint64 }
	if err := json.NewDecoder(io.LimitReader(os.Stdin, 100000)).Decode(&in); err != nil {
		panic(err)
	}
	if len(in.A) > 900 || len(in.B) > 900 {
		panic("hash limit exceeded")
	}
	var routes []map[string]any
	for _, cfg := range [][3]int{{12, 30, 3}, {16, 50, 5}} {
		e := video.BestAlignment(in.A, in.B, cfg[0], cfg[2])
		// Aligned support is diagnostic; sparse hits do not prove containment.
		offset := e.RightStart - e.LeftStart
		start, end := max(0, -offset), min(len(in.A), len(in.B)-offset)
		hits := 0
		for i := start; i < end; i++ {
			if video.Hamming(in.A[i], in.B[i+offset]) <= cfg[0] {
				hits++
			}
		}
		routes = append(routes, map[string]any{"hamming": cfg[0], "window": cfg[1], "gaps": cfg[2],
			"matched": video.Match(in.A, in.B, cfg[0], cfg[1], cfg[2]), "best": e,
			"aligned_samples": max(0, end-start), "similar_samples_at_offset": hits})
	}
	if err := json.NewEncoder(os.Stdout).Encode(routes); err != nil {
		panic(fmt.Errorf("encode: %w", err))
	}
}
