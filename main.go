package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

type entry struct {
	shortcut string
	phrase   string
}

const plistHeader = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
`

func main() {
	fmt.Println("Microsoft IME辞書をmacOS plistに変換します。")

	reader := bufio.NewReader(os.Stdin)

	inputFile := strings.TrimSpace(prompt(reader, "入力ファイル名を入力してください (デフォルト: msime.txt): "))
	if inputFile == "" {
		inputFile = "msime.txt"
	}

	outputFile := strings.TrimSpace(prompt(reader, "出力ファイル名を入力してください (デフォルト: output.plist): "))
	if outputFile == "" {
		outputFile = "output.plist"
	}

	splitChoice := strings.ToLower(strings.TrimSpace(prompt(reader, "plistファイルを分割しますか？ (y/N): ")))

	splitSize := 0
	if splitChoice == "y" {
		for {
			value := strings.TrimSpace(prompt(reader, "1つのplistファイルに含める項目数を入力してください: "))
			n, err := strconv.Atoi(value)
			if err != nil {
				fmt.Println("有効な数値を入力してください。")
				continue
			}
			if n <= 0 {
				fmt.Println("1以上の数値を入力してください。")
				continue
			}
			splitSize = n
			break
		}
	}

	if code := convert(executableDir(), inputFile, outputFile, splitSize); code != 0 {
		os.Exit(code)
	}
}

func prompt(r *bufio.Reader, message string) string {
	fmt.Print(message)
	line, err := r.ReadString('\n')
	if err != nil && line == "" {
		return ""
	}
	return strings.TrimSuffix(line, "\n")
}

func executableDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

func resolve(baseDir, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(baseDir, path)
}

func convert(baseDir, inputFile, outputFile string, splitSize int) int {
	inputPath := resolve(baseDir, inputFile)

	data, err := os.ReadFile(inputPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fmt.Printf("エラー: 入力ファイル '%s' が見つかりません。\n", inputFile)
			fmt.Printf("現在のスクリプトディレクトリ: %s\n", baseDir)
			fmt.Println("ファイルが同じディレクトリにあることを確認してください。")
		} else {
			fmt.Printf("エラー: 入力ファイルを読み込めませんでした: %v\n", err)
		}
		return 1
	}
	if !utf8.Valid(data) {
		fmt.Println("エラー: ファイルの文字コードを確認してください。UTF-8でない可能性があります。")
		return 1
	}

	dictionaryEntries := parseEntries(data)

	if splitSize == 0 || splitSize >= len(dictionaryEntries) {
		outputPath := resolve(baseDir, outputFile)
		if err := writePlistFile(outputPath, dictionaryEntries); err != nil {
			fmt.Printf("出力ファイルの書き出し中にエラーが発生しました: %v\n", err)
			return 1
		}
		fmt.Printf("変換完了。%dエントリを %s に書き出しました。\n", len(dictionaryEntries), outputFile)
		return 0
	}

	numFiles := (len(dictionaryEntries) + splitSize - 1) / splitSize
	baseName, _ := splitext(outputFile)
	for i := 0; i < numFiles; i++ {
		startIdx := i * splitSize
		endIdx := min((i+1)*splitSize, len(dictionaryEntries))
		splitOutputFile := fmt.Sprintf("%s_%d.plist", baseName, i+1)
		outputPath := resolve(baseDir, splitOutputFile)
		if err := writePlistFile(outputPath, dictionaryEntries[startIdx:endIdx]); err != nil {
			fmt.Printf("%s の書き出し中にエラーが発生しました: %v\n", splitOutputFile, err)
			return 1
		}
		fmt.Printf("分割ファイル %s に %d エントリを書き出しました。\n", splitOutputFile, endIdx-startIdx)
	}
	fmt.Printf("合計 %d 個のplistファイルに分割しました。\n", numFiles)
	return 0
}

func parseEntries(data []byte) []entry {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	entries := make([]entry, 0)
	seen := make(map[[2]string]struct{})
	for _, raw := range lines {
		if strings.HasPrefix(raw, "!") {
			continue
		}
		line := strings.TrimSpace(raw)
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			continue
		}
		key := [2]string{parts[0], parts[1]}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		entries = append(entries, entry{shortcut: parts[0], phrase: parts[1]})
	}
	return entries
}

func splitext(path string) (string, string) {
	sepIndex := strings.LastIndex(path, "/")
	dotIndex := strings.LastIndex(path, ".")
	if dotIndex <= sepIndex {
		return path, ""
	}
	for i := sepIndex + 1; i < dotIndex; i++ {
		if path[i] != '.' {
			return path[:dotIndex], path[dotIndex:]
		}
	}
	return path, ""
}

func writePlistFile(path string, entries []entry) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	if err := writePlist(w, entries); err != nil {
		f.Close()
		return err
	}
	if err := w.Flush(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func writePlist(w io.Writer, entries []entry) error {
	var b strings.Builder
	b.WriteString(plistHeader)
	b.WriteString("<plist version=\"1.0\">\n")
	if len(entries) == 0 {
		b.WriteString("<array/>\n")
	} else {
		b.WriteString("<array>\n")
		for _, e := range entries {
			phrase, err := escapePlistString(e.phrase)
			if err != nil {
				return err
			}
			shortcut, err := escapePlistString(e.shortcut)
			if err != nil {
				return err
			}
			b.WriteString("\t<dict>\n")
			b.WriteString("\t\t<key>phrase</key>\n")
			b.WriteString("\t\t<string>" + phrase + "</string>\n")
			b.WriteString("\t\t<key>shortcut</key>\n")
			b.WriteString("\t\t<string>" + shortcut + "</string>\n")
			b.WriteString("\t</dict>\n")
		}
		b.WriteString("</array>\n")
	}
	b.WriteString("</plist>\n")
	_, err := io.WriteString(w, b.String())
	return err
}

func escapePlistString(s string) (string, error) {
	for _, r := range s {
		if r <= 0x1f && r != '\t' && r != '\n' && r != '\r' {
			return "", errors.New("strings can't contain control characters; use bytes instead")
		}
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s, nil
}
