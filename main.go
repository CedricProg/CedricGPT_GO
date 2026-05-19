// CorrectionIA — Correcteur orthographique global sous Windows
//
// Ctrl+Alt+Q  -> Corriger l'orthographe
// Ctrl+Alt+D  -> Traduire (FR<->EN)
// Ctrl+Alt+A  -> Reformuler
//
// Raccourcis et prompts configurables dans config.ini (même dossier que l'exe)
// Aucune installation requise pour l'utilisateur final.

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/atotto/clipboard"
	"github.com/getlantern/systray"
)

// ─────────────────────────────────────────────────────────────────────────────
//  Windows API (syscall direct — aucune dépendance externe)
// ─────────────────────────────────────────────────────────────────────────────

var (
	user32         = syscall.NewLazyDLL("user32.dll")
	procRegHotKey  = user32.NewProc("RegisterHotKey")
	procGetMessage = user32.NewProc("GetMessageW")
	procMsgBox     = user32.NewProc("MessageBoxW")
)

const wmHotkey = 0x0312

type winMSG struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	PtX     int32
	PtY     int32
}

func winRegisterHotKey(id int, mods, vk uint32) bool {
	r, _, _ := procRegHotKey.Call(0, uintptr(id), uintptr(mods), uintptr(vk))
	return r != 0
}

func winGetMessage(msg *winMSG) int {
	r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(msg)), 0, 0, 0)
	return int(r)
}

// showError affiche une boîte de dialogue Windows (pas de console nécessaire).
func showError(title, text string) {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(text)
	procMsgBox.Call(
		0,
		uintptr(unsafe.Pointer(m)),
		uintptr(unsafe.Pointer(t)),
		0x10, // MB_ICONERROR
	)
}

func openInNotepad(path string) {
	exec.Command("notepad", path).Start()
}

// ─────────────────────────────────────────────────────────────────────────────
//  Configuration (config.ini — parseur INI maison, zéro dépendance)
// ─────────────────────────────────────────────────────────────────────────────

type appConfig struct {
	APIKey   string
	Model    string
	Hotkeys  map[string]string // "corriger" -> "ctrl+alt+q"
	Prompts  map[string]string // "corriger" -> "<system prompt>"
}

const defaultINI = `; =================================================================
;  Correction IA - Configuration
;  Modifiez ce fichier selon vos besoins.
;  Relancez CorrectionIA.exe apres toute modification.
; =================================================================

[openai]
; Votre cle API OpenAI (commence par sk-)
; Obtenez-la sur : https://platform.openai.com/api-keys
api_key = METTEZ_VOTRE_CLE_API_ICI

; Modele a utiliser — ne pas modifier sauf besoin specifique
model = gpt-4.1-mini

[raccourcis]
; Format : combinaison de ctrl / alt / shift / win
;          + une touche : a-z  ou  0-9  ou  f1-f12
; Exemples valides : ctrl+alt+q    ctrl+shift+f2    alt+f9
corriger   = ctrl+alt+q
traduire   = ctrl+alt+d
reformuler = ctrl+alt+a

[prompts]
; Instructions envoyees a l'IA pour chaque action.
; Modifiez-les pour adapter le comportement a vos besoins.

corriger_system   = Tu es un correcteur orthographique et grammatical professionnel. Corrige uniquement les fautes d'orthographe, de grammaire, de conjugaison et de ponctuation. Ne change pas le style, le registre, ni le sens. Le texte peut etre en francais, en anglais ou melange : adapte-toi. Reponds UNIQUEMENT avec le texte corrige, sans explication, sans guillemets.

traduire_system   = Tu es un traducteur professionnel. Si le texte est en francais, traduis-le en anglais. Si le texte est en anglais, traduis-le en francais. La traduction doit etre naturelle, idiomatique et grammaticalement correcte — pas forcement litterale. Reponds UNIQUEMENT avec la traduction, sans explication, sans guillemets.

reformuler_system = Tu es un assistant redactionnel expert. Reformule le texte pour le rendre plus clair, fluide et professionnel, tout en conservant le sens original. Si le texte semble desordonné ou en vrac, reorganise-le. Reponds UNIQUEMENT avec le texte reformule, sans explication, sans guillemets.
`

// parseINI est un parseur INI minimal : sections [x], clé=valeur, commentaires ;
func parseINI(data string) map[string]map[string]string {
	result := map[string]map[string]string{}
	section := ""
	for _, rawLine := range strings.Split(data, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			if _, exists := result[section]; !exists {
				result[section] = map[string]string{}
			}
			continue
		}
		if idx := strings.IndexByte(line, '='); idx > 0 && section != "" {
			key := strings.TrimSpace(strings.ToLower(line[:idx]))
			val := strings.TrimSpace(line[idx+1:])
			result[section][key] = val
		}
	}
	return result
}

func iniGet(ini map[string]map[string]string, section, key, fallback string) string {
	if s, ok := ini[section]; ok {
		if v, ok := s[key]; ok && v != "" {
			return v
		}
	}
	return fallback
}

func loadConfig(path string) *appConfig {
	// Créer le fichier de config s'il n'existe pas
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err2 := os.WriteFile(path, []byte(defaultINI), 0644); err2 != nil {
			showError("Erreur", "Impossible de créer config.ini :\n"+err2.Error())
			os.Exit(1)
		}
		openInNotepad(path)
		showError("Configuration requise",
			"Le fichier config.ini a été créé.\n\n"+
				"1. Entrez votre clé API OpenAI dans 'api_key'\n"+
				"2. Sauvegardez le fichier (Ctrl+S)\n"+
				"3. Relancez CorrectionIA.exe")
		os.Exit(0)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		showError("Erreur lecture", "Impossible de lire config.ini :\n"+err.Error())
		os.Exit(1)
	}

	ini := parseINI(string(raw))

	apiKey := iniGet(ini, "openai", "api_key", "")
	if apiKey == "" || apiKey == "METTEZ_VOTRE_CLE_API_ICI" {
		openInNotepad(path)
		showError("Clé API manquante",
			"Entrez votre clé API OpenAI (sk-...) dans config.ini\n"+
				"puis relancez CorrectionIA.exe.")
		os.Exit(1)
	}

	return &appConfig{
		APIKey: apiKey,
		Model:  iniGet(ini, "openai", "model", "gpt-4.1-mini"),
		Hotkeys: map[string]string{
			"corriger":   iniGet(ini, "raccourcis", "corriger", "ctrl+alt+q"),
			"traduire":   iniGet(ini, "raccourcis", "traduire", "ctrl+alt+d"),
			"reformuler": iniGet(ini, "raccourcis", "reformuler", "ctrl+alt+a"),
		},
		Prompts: map[string]string{
			"corriger":   iniGet(ini, "prompts", "corriger_system", "Corrige le texte. Reponds uniquement avec le resultat."),
			"traduire":   iniGet(ini, "prompts", "traduire_system", "Traduis le texte FR->EN ou EN->FR. Reponds uniquement avec la traduction."),
			"reformuler": iniGet(ini, "prompts", "reformuler_system", "Reformule le texte. Reponds uniquement avec le resultat."),
		},
	}
}

// ─────────────────────────────────────────────────────────────────────────────
//  API OpenAI
// ─────────────────────────────────────────────────────────────────────────────

type chatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type chatReq struct {
	Model       string    `json:"model"`
	Messages    []chatMsg `json:"messages"`
	MaxTokens   int       `json:"max_tokens"`
	Temperature float64   `json:"temperature"`
}
type chatResp struct {
	Choices []struct {
		Message chatMsg `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

var httpClient = &http.Client{Timeout: 30 * time.Second}

func callOpenAI(apiKey, model, systemPrompt, userContent string, temp float64) (string, error) {
	body, _ := json.Marshal(chatReq{
		Model: model,
		Messages: []chatMsg{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userContent},
		},
		MaxTokens:   2048,
		Temperature: temp,
	})

	req, err := http.NewRequest("POST", "https://api.openai.com/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var cr chatResp
	if err := json.NewDecoder(resp.Body).Decode(&cr); err != nil {
		return "", err
	}
	if cr.Error != nil {
		return "", fmt.Errorf("OpenAI: %s", cr.Error.Message)
	}
	if len(cr.Choices) == 0 {
		return "", fmt.Errorf("reponse vide")
	}
	return strings.TrimSpace(cr.Choices[0].Message.Content), nil
}

// ─────────────────────────────────────────────────────────────────────────────
//  Actions presse-papier (thread-safe)
// ─────────────────────────────────────────────────────────────────────────────

var mu sync.Mutex

func cleanQuotes(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) >= 2 {
		f, l := r[0], r[len(r)-1]
		if (f == '"' && l == '"') || (f == '\u00ab' && l == '\u00bb') {
			r = r[1 : len(r)-1]
		}
	}
	return strings.TrimSpace(string(r))
}

func handleAction(cfg *appConfig, action string, temp float64) {
	// Un seul appel API à la fois — les suivants sont ignorés silencieusement
	if !mu.TryLock() {
		return
	}
	defer mu.Unlock()

	text, err := clipboard.ReadAll()
	if err != nil || strings.TrimSpace(text) == "" {
		return
	}

	labels := map[string]string{
		"corriger":   "Texte a corriger",
		"traduire":   "Texte a traduire",
		"reformuler": "Texte a reformuler",
	}
	userContent := labels[action] + " :\n\n" + strings.TrimSpace(text)

	result, err := callOpenAI(cfg.APIKey, cfg.Model, cfg.Prompts[action], userContent, temp)
	if err != nil {
		return // Silencieux : pas de log, pas de popup
	}
	clipboard.WriteAll(cleanQuotes(result))
}

// ─────────────────────────────────────────────────────────────────────────────
//  Raccourcis clavier globaux (Windows RegisterHotKey)
// ─────────────────────────────────────────────────────────────────────────────

const (
	modAlt   uint32 = 0x0001
	modCtrl  uint32 = 0x0002
	modShift uint32 = 0x0004
	modWin   uint32 = 0x0008
)

// Codes virtuels Windows pour les touches courantes
var vkMap = map[string]uint32{
	"a": 0x41, "b": 0x42, "c": 0x43, "d": 0x44, "e": 0x45,
	"f": 0x46, "g": 0x47, "h": 0x48, "i": 0x49, "j": 0x4A,
	"k": 0x4B, "l": 0x4C, "m": 0x4D, "n": 0x4E, "o": 0x4F,
	"p": 0x50, "q": 0x51, "r": 0x52, "s": 0x53, "t": 0x54,
	"u": 0x55, "v": 0x56, "w": 0x57, "x": 0x58, "y": 0x59, "z": 0x5A,
	"0": 0x30, "1": 0x31, "2": 0x32, "3": 0x33, "4": 0x34,
	"5": 0x35, "6": 0x36, "7": 0x37, "8": 0x38, "9": 0x39,
	"f1": 0x70, "f2": 0x71, "f3": 0x72, "f4": 0x73,
	"f5": 0x74, "f6": 0x75, "f7": 0x76, "f8": 0x77,
	"f9": 0x78, "f10": 0x79, "f11": 0x7A, "f12": 0x7B,
}

type hotkeyEntry struct {
	mods   uint32
	vk     uint32
	action func()
}

// parseHotkey convertit "ctrl+alt+q" en mods + vk
func parseHotkey(s string) (uint32, uint32, error) {
	var mods, vk uint32
	for _, part := range strings.Split(strings.ToLower(strings.TrimSpace(s)), "+") {
		part = strings.TrimSpace(part)
		switch part {
		case "ctrl":
			mods |= modCtrl
		case "alt":
			mods |= modAlt
		case "shift":
			mods |= modShift
		case "win":
			mods |= modWin
		default:
			code, ok := vkMap[part]
			if !ok {
				return 0, 0, fmt.Errorf("touche inconnue : '%s'", part)
			}
			vk = code
		}
	}
	if vk == 0 {
		return 0, 0, fmt.Errorf("pas de touche principale dans '%s'", s)
	}
	return mods, vk, nil
}

// runHotkeyLoop tourne dans une goroutine verrouillée sur son OS thread.
// C'est le seul moyen fiable d'utiliser RegisterHotKey + GetMessage sur Windows.
func runHotkeyLoop(entries []hotkeyEntry) {
	runtime.LockOSThread() // Ce thread ne sera jamais partagé avec d'autres goroutines

	for i, e := range entries {
		if !winRegisterHotKey(i+1, e.mods, e.vk) {
			showError("Raccourci indisponible",
				fmt.Sprintf("Le raccourci #%d est déjà utilisé par un autre programme.\n"+
					"Modifiez-le dans config.ini et relancez.", i+1))
		}
	}

	var msg winMSG
	for {
		r := winGetMessage(&msg)
		if r <= 0 {
			break
		}
		if msg.Message == wmHotkey {
			id := int(msg.WParam)
			if id >= 1 && id <= len(entries) {
				go entries[id-1].action() // Appel API dans une goroutine séparée
			}
		}
	}
}

// ─────────────────────────────────────────────────────────────────────────────
//  Icône system tray (générée en pur Go — pas de fichier image externe)
// ─────────────────────────────────────────────────────────────────────────────

func generateIcon() []byte {
	const size = 32

	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	green := color.NRGBA{22, 163, 74, 255}
	white := color.NRGBA{255, 255, 255, 255}
	dark := color.NRGBA{15, 15, 15, 255} // fond sombre opaque (pas de transparence)

	// Fond entièrement opaque — la transparence rend l'icône invisible sur Windows
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.Set(x, y, dark)
		}
	}

	cx, cy := float64(size)/2, float64(size)/2
	outer := float64(size)/2 - 1
	inner := outer - 6

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			d := math.Sqrt(dx*dx + dy*dy)
			if d > outer {
				continue
			}
			img.Set(x, y, green)
			angle := math.Atan2(dy, dx) * 180 / math.Pi
			if d >= inner && !(angle >= -50 && angle <= 50) {
				img.Set(x, y, white)
			}
		}
	}

	// Encoder en PNG d'abord
	var pngBuf bytes.Buffer
	png.Encode(&pngBuf, img)
	pngData := pngBuf.Bytes()

	// Envelopper dans le format ICO — requis par Windows pour les icônes de tray
	// Structure : header 6 octets + directory entry 16 octets + données PNG
	pngLen := uint32(len(pngData))
	offset := uint32(22) // 6 (header) + 16 (entry)

	var ico bytes.Buffer
	// ICONDIR header
	ico.Write([]byte{0, 0, 1, 0, 1, 0}) // reserved=0, type=1, count=1
	// ICONDIRENTRY
	ico.WriteByte(byte(size)) // width
	ico.WriteByte(byte(size)) // height
	ico.WriteByte(0)          // color count (0 = plus de 256 couleurs)
	ico.WriteByte(0)          // reserved
	ico.WriteByte(1); ico.WriteByte(0)  // planes = 1
	ico.WriteByte(32); ico.WriteByte(0) // bit count = 32bpp
	// taille des données image (little-endian uint32)
	ico.Write([]byte{byte(pngLen), byte(pngLen >> 8), byte(pngLen >> 16), byte(pngLen >> 24)})
	// offset des données image (little-endian uint32)
	ico.Write([]byte{byte(offset), byte(offset >> 8), byte(offset >> 16), byte(offset >> 24)})
	// données PNG
	ico.Write(pngData)

	return ico.Bytes()
}

// ─────────────────────────────────────────────────────────────────────────────
//  System tray
// ─────────────────────────────────────────────────────────────────────────────

var globalCfg *appConfig

func onReady() {
	systray.SetIcon(generateIcon())
	systray.SetTooltip("Correction IA — Actif")

	mTitle := systray.AddMenuItem("● Correction IA  ["+globalCfg.Model+"]", "")
	mTitle.Disable()
	systray.AddSeparator()

	// Affiche les raccourcis configurés dynamiquement
	for _, action := range []struct {
		key   string
		label string
	}{
		{"corriger", "Corriger"},
		{"traduire", "Traduire"},
		{"reformuler", "Reformuler"},
	} {
		hk := strings.ToUpper(globalCfg.Hotkeys[action.key])
		m := systray.AddMenuItem(hk+"   —   "+action.label, "")
		m.Disable()
	}

	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Quitter", "Quitter Correction IA")

	go func() {
		<-mQuit.ClickedCh
		systray.Quit()
	}()

	// Construit la liste des raccourcis et lance la boucle
	type actionSpec struct {
		name string
		temp float64
	}
	specs := []actionSpec{
		{"corriger", 0.0},
		{"traduire", 0.1},
		{"reformuler", 0.5},
	}

	var entries []hotkeyEntry
	for _, spec := range specs {
		hotkeyStr := globalCfg.Hotkeys[spec.name]
		mods, vk, err := parseHotkey(hotkeyStr)
		if err != nil {
			showError("Config invalide",
				"Raccourci invalide pour '"+spec.name+"' : "+hotkeyStr+"\n"+err.Error())
			continue
		}
		name := spec.name
		temp := spec.temp
		entries = append(entries, hotkeyEntry{
			mods:   mods,
			vk:     vk,
			action: func() { handleAction(globalCfg, name, temp) },
		})
	}

	go runHotkeyLoop(entries)
}

func onExit() {
	os.Exit(0)
}

// ─────────────────────────────────────────────────────────────────────────────
//  Main
// ─────────────────────────────────────────────────────────────────────────────

func main() {
	// Trouver le dossier de l'exécutable (fonctionne même en double-clic)
	exe, err := os.Executable()
	if err != nil {
		showError("Erreur", "Impossible de localiser l'exécutable.")
		os.Exit(1)
	}
	configPath := filepath.Join(filepath.Dir(exe), "config.ini")
	globalCfg = loadConfig(configPath)

	// systray.Run bloque jusqu'au Quit — doit être appelé depuis le main
	systray.Run(onReady, onExit)
}
