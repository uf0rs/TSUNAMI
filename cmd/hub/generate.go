package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"stressforge/internal/protocol"
)

// Шаблон агента вшивается в хаб при сборке (build.ps1 кладёт его сюда).
// При генерации маркер AddrPlaceholder заменяется на «ip:port» хаба —
// так exe привязывается к ПК, где был создан.
//
//go:embed agent-template.exe
var agentTemplate []byte

// generateAgent создаёт агента с вшитым адресом хаба.
func generateAgent(hubAddr, outPath string) error {
	if len(agentTemplate) == 0 {
		return fmt.Errorf("шаблон агента пуст — пересоберите проект (build.ps1)")
	}
	ph := []byte(protocol.AddrPlaceholder)
	cnt := bytes.Count(agentTemplate, ph)
	if cnt == 0 {
		return fmt.Errorf("маркер адреса не найден в шаблоне — пересоберите проект (build.ps1)")
	}
	if cnt > 1 {
		return fmt.Errorf("маркер адреса найден %d раз (нужно 1) — пересоберите проект", cnt)
	}
	if len(hubAddr) >= len(ph) {
		return fmt.Errorf("адрес хаба слишком длинный: %q", hubAddr)
	}
	if !strings.Contains(hubAddr, ":") {
		return fmt.Errorf("адрес должен быть вида ip:port, получено %q", hubAddr)
	}

	buf := make([]byte, len(agentTemplate))
	copy(buf, agentTemplate)
	idx := bytes.Index(buf, ph)
	// маркер → адрес + нулевой хвост (та же длина)
	copy(buf[idx:], hubAddr)
	for i := idx + len(hubAddr); i < idx+len(ph); i++ {
		buf[i] = 0
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(outPath, buf, 0o755); err != nil {
		return err
	}
	return nil
}

// uniquePath подбирает имя файла, не перезаписывая существующий.
func uniquePath(dir, base string) string {
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	p := filepath.Join(dir, base)
	for i := 2; ; i++ {
		if _, err := os.Stat(p); os.IsNotExist(err) {
			return p
		}
		p = filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, i, ext))
	}
}
