package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/atotto/clipboard"
	"github.com/cheggaaa/pb/v3"
)

const baseURL = "https://tmp.o3o.top/"

func main() {
	files := os.Args[1:]
	if len(files) == 0 {
		fmt.Fprintf(os.Stderr, "用法: %s 文件 [文件 ...]\n", filepath.Base(os.Args[0]))
		os.Exit(1)
	}

	errs := make([]error, len(files))
	var total int64
	for i, path := range files {
		info, err := os.Stat(path)
		if err != nil {
			errs[i] = err
			continue
		}
		if !info.Mode().IsRegular() {
			errs[i] = errors.New("不是普通文件")
			continue
		}
		total += info.Size()
	}

	var bar *pb.ProgressBar
	if total > 0 {
		bar = pb.Full.Start64(total)
	}

	links := make([]string, len(files))
	var wg sync.WaitGroup
	for i, path := range files {
		if errs[i] != nil {
			continue
		}
		wg.Add(1)
		go func(i int, path string) {
			defer wg.Done()
			links[i], errs[i] = uploadFile(path, bar)
		}(i, path)
	}
	wg.Wait()

	if bar != nil {
		bar.Finish()
	}

	var okLinks, failures []string
	for i, path := range files {
		if errs[i] != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", path, errs[i]))
			continue
		}
		okLinks = append(okLinks, links[i])
	}

	if len(okLinks) > 0 {
		// 无剪贴板的服务端环境会写入失败，静默忽略
		if clipboard.WriteAll(strings.Join(okLinks, "\n")) == nil {
			fmt.Println("链接已复制到剪切板：")
		}
		for _, link := range okLinks {
			fmt.Println(link)
		}
	}

	if len(failures) > 0 {
		fmt.Fprintln(os.Stderr, "上传失败：")
		for _, msg := range failures {
			fmt.Fprintln(os.Stderr, "  "+msg)
		}
		os.Exit(1)
	}
}

func uploadFile(path string, bar *pb.ProgressBar) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return "", err
	}

	var body io.Reader = file
	if bar != nil {
		body = bar.NewProxyReader(file)
	}

	endpoint := baseURL + url.PathEscape(filepath.Base(path))
	req, err := http.NewRequest(http.MethodPut, endpoint, body)
	if err != nil {
		return "", err
	}
	req.ContentLength = info.Size()

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return "", err
	}
	link := strings.TrimSpace(string(data))
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		if link == "" {
			return "", fmt.Errorf("服务端返回 %s", resp.Status)
		}
		return "", fmt.Errorf("服务端返回 %s: %s", resp.Status, link)
	}
	if link == "" {
		link = endpoint
	}
	return link, nil
}
