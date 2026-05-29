package main

import (
	"container/heap"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	var path string
	var progress atomic.Int64
	var size int64
	result := make(chan int64)
	done := make(chan int)

	start := time.Now()
	top := &TopHeap{
		Heap: MinHeap{},
	}
	heap.Init(&top.Heap)

	path = selectPath()
	fmt.Println("Path selected:", path)

	ticker := time.NewTicker(500 * time.Millisecond)
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		log.Fatal(err)
	}

	go func() { result <- dirSize(path, path, top, &progress) }()

	go func() {
		for {
			select {
			case <-ticker.C:
				s, accurateSize := formatSize(progress.Load())
				fmt.Printf("progress: %v %s\r", accurateSize, s)
			case <-done:
				return
			}
		}
	}()
	size = <-result
	ticker.Stop()
	close(done)

	s, accurateSize := formatSize(size)
	fmt.Printf("Total Size: %v %s\n", accurateSize, s)
	fmt.Println(strings.Repeat("-", 20))

	fmt.Println("Top directories:")
	for _, v := range top.Heap {
		s, subDirSize := formatSize(v.Size)
		fmt.Printf("%s: %v %s\n", v.Path, subDirSize, s)
	}
	elapsed := time.Since(start)
	fmt.Println("Time taken:", elapsed)
}

type DirStat struct {
	Path string
	Size int64
}

type MinHeap []DirStat

type TopHeap struct {
	Heap MinHeap
	Mu   sync.Mutex
}

func (h MinHeap) Len() int {
	return len(h)
}

func (h MinHeap) Less(i, j int) bool {
	return h[i].Size < h[j].Size
}

func (h MinHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
}

func (h *MinHeap) Push(x any) {
	*h = append(*h, x.(DirStat))
}

func (h *MinHeap) Pop() any {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[0 : n-1]
	return x
}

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

func dirSize(root string, path string, t *TopHeap, progress *atomic.Int64) int64 {
	var wg sync.WaitGroup
	var total int64
	topN := 3

	files, err := os.ReadDir(path)
	if err != nil {
		fmt.Println(err)
	}
	childChan := make(chan int64)

	for _, file := range files {
		info, err := file.Info()
		if err != nil {
			continue
		}
		if file.IsDir() {
			wg.Add(1)
			childPath := filepath.Join(path, file.Name())
			go func() {
				defer wg.Done()
				size := dirSize(root, childPath, t, progress)
				childChan <- size
			}()
		} else {
			progress.Add(info.Size())
			total += info.Size()
		}
	}
	go func() {
		wg.Wait()
		close(childChan)
	}()
	for childSizes := range childChan {
		total += childSizes
	}

	d := DirStat{
		Path: path,
		Size: total,
	}

	if root != path {
		t.Mu.Lock()
		if t.Heap.Len() < topN {
			heap.Push(&t.Heap, d)
		} else if d.Size > t.Heap[0].Size {
			heap.Pop(&t.Heap)
			heap.Push(&t.Heap, d)
		}
		t.Mu.Unlock()
	}

	return total
}

func selectPath() (path string) {
	if len(os.Args) < 2 {
		find := exec.Command("find", "-L", "/home/axle/", "-type", "d")
		fzf := exec.Command("fzf")
		fzf.Stdin, _ = find.StdoutPipe()
		fzf.Stderr = os.Stderr
		err := find.Start()
		if err != nil {
			log.Fatal(err)
		}
		out, _ := fzf.Output()
		path = strings.TrimSpace(string(out))
	} else {
		path = os.Args[1]
	}
	return path
}
