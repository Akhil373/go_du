package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
)

func formatSize(size int64) (string, float64) {
	const (
		kb = 1024
		mb = 1024 * 1024
		gb = 1024 * 1024 * 1024
	)

	switch {
	case size >= gb:
		return "GiB", float64(size) / gb
	case size >= mb:
		return "MiB", float64(size) / mb
	case size >= kb:
		return "KiB", float64(size) / kb
	default:
		return "B", float64(size)
	}
}

func dirSize(path string, totSize *atomic.Int64, wg *sync.WaitGroup) {
	defer wg.Done()
	files, err := os.ReadDir(path)
	if err != nil {
		fmt.Println(err)
	}
	for _, file := range files {
		info, err := file.Info()
		if err != nil {
			fmt.Println(err)
		}
		totSize.Add(info.Size())
		if file.IsDir() {
			wg.Add(1)
			fullPath := filepath.Join(path, file.Name())
			go dirSize(fullPath, totSize, wg)
		}
	}
}

func main() {
	var path string
	var size atomic.Int64
	var wg sync.WaitGroup

	find := exec.Command("find", "-L", "/home/axle/", "-type", "d")
	fzf := exec.Command("fzf")
	fzf.Stdin, _ = find.StdoutPipe()
	fzf.Stderr = os.Stderr
	find.Start()
	out, _ := fzf.Output()
	path = strings.TrimSpace(string(out))

	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		log.Fatal(err)
	}

	wg.Add(1)
	go dirSize(path, &size, &wg)
	wg.Wait()
	s, accurateSize := formatSize(size.Load())
	fmt.Println(accurateSize, s)
}
