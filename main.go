package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var ansiRegex = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// ANSI Colors
const (
	ColorReset  = "\033[0m"
	ColorBold   = "\033[1m"
	ColorDim    = "\033[2m"
	ColorGreen  = "\033[92m"
	ColorCyan   = "\033[96m"
	ColorYellow = "\033[93m"
	ColorRed    = "\033[91m"
)

func useColor() bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	fileInfo, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fileInfo.Mode() & os.ModeCharDevice) != 0
}

func colorize(text, color string) string {
	if !useColor() {
		return text
	}
	return color + text + ColorReset
}

func visualLen(s string) int {
	clean := ansiRegex.ReplaceAllString(s, "")
	return len([]rune(clean))
}

func padRight(s string, width int) string {
	vl := visualLen(s)
	if vl >= width {
		return s
	}
	return s + strings.Repeat(" ", width-vl)
}

// ==================== CLI COMMANDS ====================

func cmdList() {
	cmdCurrent()
}

func cmdSave(name string) {
	if err := ensureDirs(); err != nil {
		fmt.Printf("Error creating directory: %v\n", err)
		return
	}

	paths := getPaths()
	activeInfo, activeTok, fromFile := readActiveTokenInfo()
	if activeInfo == nil || activeTok == nil {
		fmt.Println(colorize("❌ Error: Active token file not found at ~/.gemini/antigravity-cli/antigravity-oauth-token", ColorRed))
		fmt.Println("   Please run `agy` to log in before saving a profile.")
		return
	}
	if !fromFile {
		if data, err := json.MarshalIndent(activeTok, "", "  "); err == nil {
			_ = atomicWriteFile(paths.TokenPath, data, 0600)
		}
	}

	reader := bufio.NewReader(os.Stdin)
	if name == "" {
		defaultName := "default"
		if strings.Contains(activeInfo.Email, "@") {
			defaultName = strings.Split(activeInfo.Email, "@")[0]
		}
		fmt.Printf("Enter profile name [Default: %s]: ", defaultName)
		input, _ := reader.ReadString('\n')
		name = strings.TrimSpace(input)
		if name == "" {
			name = defaultName
		}
	}

	name = sanitizeName(name)
	if name == "" {
		fmt.Println(colorize("❌ Invalid profile name. Only letters, numbers, _, and - are allowed.", ColorRed))
		return
	}

	targetPath := filepath.Join(paths.ProfilesDir, name+".json")
	if _, err := os.Stat(targetPath); err == nil {
		fmt.Printf("Profile '%s' already exists. Overwrite? [y/N]: ", name)
		confirm, _ := reader.ReadString('\n')
		if strings.ToLower(strings.TrimSpace(confirm)) != "y" {
			fmt.Println("Cancelled.")
			return
		}
	}

	// Verify account status with Google before saving
	fmt.Print(colorize("🔍 Verifying account status with Google...", ColorDim))
	ctxCheck, cancelCheck := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancelCheck()
	q := fetchProfileQuota(ctxCheck, paths.TokenPath)
	if q.Err != nil && strings.Contains(q.Err.Error(), "Verify your account") {
		fmt.Println()
		fmt.Println(colorize("❌ Cannot save profile: Account requires security verification by Google (\"Verify your account\").", ColorBold+ColorRed))
		fmt.Println(colorize("   Please open your browser, complete Google's verification checkpoint, and try again.", ColorYellow))
		return
	}
	if q.Err == nil {
		fmt.Println(colorize(" ✓ Account healthy", ColorGreen))
	} else {
		fmt.Printf(colorize(" (Notice: %v)\n", ColorYellow), q.Err)
	}

	if err := copyFile(paths.TokenPath, targetPath, 0600); err != nil {
		fmt.Printf(colorize("❌ Error saving profile file: %v\n", ColorRed), err)
		return
	}
	_ = os.WriteFile(paths.CurrentFile, []byte(name), 0600)

	fmt.Println(colorize(fmt.Sprintf("✅ Profile saved successfully: %s", name), ColorBold+ColorGreen))
	fmt.Printf("   Email: %s\n", colorize(activeInfo.Email, ColorCyan))
	fmt.Printf("   Name : %s\n", activeInfo.Name)
}

func cmdSwitch(name string) {
	name = sanitizeName(name)
	paths := getPaths()

	profiles, _ := getAllProfiles()
	var targetProfile *ProfileInfo
	for _, p := range profiles {
		if strings.EqualFold(p.ProfileName, name) {
			targetProfile = &p
			break
		}
	}

	if targetProfile == nil {
		fmt.Println(colorize(fmt.Sprintf("❌ Profile not found: '%s'", name), ColorRed))
		cmdList()
		return
	}

	if targetProfile.IsActive {
		fmt.Println(colorize(fmt.Sprintf("ℹ️  Profile '%s' is ALREADY active. No switch needed.", name), ColorYellow))
		return
	}

	if targetProfile.IsCoolingDown {
		fmt.Println(colorize(fmt.Sprintf("⚠️  Note: Profile '%s' is currently in cooldown (%s remaining).", name, targetProfile.CooldownRemain), ColorYellow))
	}

	if err := switchProfileByName(targetProfile.ProfileName); err != nil {
		fmt.Printf(colorize("❌ Error switching profile: %v\n", ColorRed), err)
		return
	}

	info, _ := readTokenInfo(paths.TokenPath)
	email := "N/A"
	nameUser := "N/A"
	statusTok := "N/A"
	if info != nil {
		email = info.Email
		nameUser = info.Name
		statusTok = info.StatusToken
	}

	fmt.Println()
	fmt.Println(colorize(fmt.Sprintf("🚀 SWITCHED TO PROFILE: %s", strings.ToUpper(targetProfile.ProfileName)), ColorBold+ColorGreen))
	fmt.Println(colorize(strings.Repeat("═", 50), ColorDim))
	fmt.Printf("   Email : %s\n", colorize(email, ColorBold+ColorCyan))
	fmt.Printf("   Name  : %s\n", nameUser)
	fmt.Printf("   Token : %s\n", statusTok)
	fmt.Println(colorize(strings.Repeat("═", 50), ColorDim))
	fmt.Println(colorize("👉 You can now run `agy` with this account!", ColorGreen))
	fmt.Println()
}

func cmdNext() {
	nextName, err := switchNextProfile("Manual switch")
	if err != nil {
		fmt.Println(colorize(fmt.Sprintf("❌ Cannot switch: %v", err), ColorRed))
		return
	}

	paths := getPaths()
	info, _ := readTokenInfo(paths.TokenPath)
	email := "N/A"
	if info != nil {
		email = info.Email
	}

	fmt.Println()
	fmt.Println(colorize(fmt.Sprintf("🔄 ROTATED TO NEXT PROFILE: %s", strings.ToUpper(nextName)), ColorBold+ColorGreen))
	fmt.Printf("   Email: %s\n", colorize(email, ColorCyan))
	fmt.Println()
}

// printQuotaError prints the explicit quota error for a profile without hiding
// status codes, reasons, or explanatory messages.
func printQuotaError(err error, prefix string) {
	summary := formatQuotaErrorShort(err)
	fmt.Printf("%sError  : %s\n", prefix, colorize("❌ "+summary, ColorRed))
	if detail := formatQuotaErrorDetail(err); detail != "" {
		fmt.Printf("%s         %s\n", prefix, colorize(detail, ColorYellow))
	}
}

// printQuotaLine prints a model's 5h and weekly quota bars from retrieveUserQuotaSummary.
func printQuotaLine(modelLabel, prefix string, hasSummary bool, fiveH, weekly QuotaWindow) {
	if !hasSummary {
		fmt.Printf("%s%-6s : %s\n", prefix, modelLabel, colorize("N/A (group missing in quota summary)", ColorYellow))
		return
	}

	// Free-tier accounts have no 5h bucket; skip it instead of showing a fake 0%.
	if fiveH.Present {
		fiveHInfo := formatBucketResetCompact(fiveH.ResetTime, false)
		fiveHRemaining := fiveH.Remaining
		// The server sets disabled=true on the 5h bucket once the weekly limit is
		// hit ("the 5-hour limit does not currently apply"). Nothing is usable
		// then, so show 0% instead of the misleading 100%.
		if fiveH.Disabled {
			fiveHInfo = "blocked by weekly cap"
			fiveHRemaining = 0
		}
		printQuotaBarLine(prefix, modelLabel+" 5h", fiveHRemaining, fiveHInfo)
	}
	if weekly.Present {
		printQuotaBarLine(prefix, modelLabel+" 1w", weekly.Remaining, formatBucketResetCompact(weekly.ResetTime, true))
	}
}

func printQuotaBarLine(prefix, label string, remaining float64, resetInfo string) {
	pct := remaining * 100
	line := fmt.Sprintf("%s%-9s %s [%s] %5.1f%%", prefix, label, quotaStatusEmoji(remaining), formatQuotaBar(remaining), pct)
	if resetInfo != "" {
		line += "  " + colorize(resetInfo, ColorDim)
	}
	fmt.Println(line)
}

func cmdCurrent() {
	profiles, _ := getAllProfiles()
	if len(profiles) == 0 {
		fmt.Println()
		fmt.Println(colorize("❌ No saved profiles found.", ColorYellow))
		fmt.Printf("Tip: Run %s to save your active account.\n\n", colorize("agys save <name>", ColorGreen))
		return
	}

	finishUpdateCheck := StartUpdateCheck()
	quotas := fetchAllProfilesQuota(profiles, 8*time.Second)

	fmt.Println()
	fmt.Println(colorize("📊 AGY ACCOUNTS STATUS & QUOTA", ColorBold+ColorCyan))
	fmt.Println(colorize(strings.Repeat("═", 58), ColorDim))

	for idx, p := range profiles {
		q := quotas[p.ProfileName]

		badge := colorize("○ Ready", ColorDim)
		if p.IsActive {
			badge = colorize("● ACTIVE", ColorBold+ColorGreen)
		} else if p.IsCoolingDown {
			badge = colorize("🟡 "+p.CooldownRemain+" cooldown", ColorYellow)
		}

		pTitle := fmt.Sprintf("[%d] %s", idx+1, p.ProfileName)
		if p.IsActive {
			pTitle = colorize(pTitle, ColorBold)
		}

		fmt.Printf("%s (%s)\n", pTitle, badge)
		fmt.Printf("    Email  : %s\n", colorize(p.Email, ColorCyan))

		if q.Err != nil {
			printQuotaError(q.Err, "    ")
		} else {
			printQuotaLine("Claude", "    ", q.ClaudeHasSummary, q.Claude5h, q.ClaudeWeekly)
			printQuotaLine("Gemini", "    ", q.GeminiHasSummary, q.Gemini5h, q.GeminiWeekly)
		}

		if idx < len(profiles)-1 {
			fmt.Println(colorize("    "+strings.Repeat("─", 50), ColorDim))
		}
	}

	fmt.Println(colorize(strings.Repeat("═", 58), ColorDim))
	hasActive := false
	for _, p := range profiles {
		if p.IsActive {
			hasActive = true
			break
		}
	}
	if !hasActive {
		if activeInfo, _, _ := readActiveTokenInfo(); activeInfo != nil && activeInfo.Email != "" && activeInfo.Email != "Unknown email" {
			fmt.Printf("%s\n", colorize(fmt.Sprintf("⚠️  Active credentials belong to unsaved account: %s (run 'agys save <name>')", activeInfo.Email), ColorYellow))
		}
	}
	fmt.Println()
	finishUpdateCheck(800 * time.Millisecond)
}

func selectProfileInteractive(profiles []ProfileInfo) int {
	if len(profiles) == 0 {
		return -1
	}

	selectedIdx := 0
	for i, p := range profiles {
		if p.IsActive {
			selectedIdx = i
			break
		}
	}

	quotas := fetchAllProfilesQuota(profiles, 8*time.Second)

	totalLines := len(profiles) + 6

	render := func(selectedIdx int) {

		fmt.Print(colorize("📋 SELECT AGY ACCOUNT", ColorBold+ColorCyan) + "\033[K\r\n")
		fmt.Print(colorize(strings.Repeat("═", 86), ColorDim) + "\033[K\r\n")

		header := fmt.Sprintf("  %-4s %-12s %-26s %-12s %-12s %-12s", "ID", "PROFILE", "EMAIL", "CLAUDE", "GEMINI", "STATUS")
		fmt.Print(header + "\033[K\r\n")
		fmt.Print(colorize(strings.Repeat("─", 86), ColorDim) + "\033[K\r\n")

		for idx, p := range profiles {
			isSelected := (idx == selectedIdx)
			q := quotas[p.ProfileName]

			status := colorize("○ Ready", ColorDim)
			if p.IsActive {
				status = colorize("● ACTIVE", ColorBold+ColorGreen)
				if q.Err != nil {
					status += " " + colorize("("+formatQuotaErrorShort(q.Err)+")", ColorRed)
				}
			} else if p.IsCoolingDown {
				status = colorize("🟡 "+p.CooldownRemain, ColorYellow)
			} else if q.Err != nil {
				status = colorize("❌ "+formatQuotaErrorShort(q.Err), ColorRed)
			} else if q.ClaudeRemaining < 0.05 && q.ClaudeResetTime != "" {
				if t, err := time.Parse(time.RFC3339, q.ClaudeResetTime); err == nil && time.Until(t) > 5*time.Hour+15*time.Minute {
					status = colorize("🔴 Weekly Cap", ColorRed)
				}
			}

			pName := p.ProfileName
			if p.IsActive {
				pName = colorize(pName, ColorBold)
			}

			claudeBadge := formatQuotaBadge(q.ClaudeRemaining, q.Err)
			geminiBadge := formatQuotaBadge(q.GeminiRemaining, q.Err)

			pointer := "  "
			sttStr := fmt.Sprintf("[%d]", idx+1)
			if isSelected {
				pointer = colorize("❯ ", ColorBold+ColorCyan)
				sttStr = colorize(sttStr, ColorBold+ColorCyan)
				pName = colorize(p.ProfileName, ColorBold)
			} else {
				sttStr = colorize(sttStr, ColorDim)
			}

			row := fmt.Sprintf("%s%-4s %-12s %-26s %-12s %-12s %s\033[K\r\n",
				pointer,
				padRight(sttStr, 4),
				padRight(pName, 12),
				padRight(p.Email, 26),
				padRight(claudeBadge, 12),
				padRight(geminiBadge, 12),
				status,
			)
			fmt.Print(row)
		}

		fmt.Print(colorize(strings.Repeat("─", 86), ColorDim) + "\033[K\r\n")
		helpText := fmt.Sprintf("%s • %s • %s • %s",
			colorize("↑/↓ or j/k: navigate", ColorCyan),
			colorize("Enter: switch", ColorBold+ColorGreen),
			colorize("1-9: jump", ColorYellow),
			colorize("q/Esc: cancel", ColorDim),
		)
		fmt.Print(helpText + "\033[K\r\n")
	}

	return runMenu(len(profiles), selectedIdx, totalLines, render)
}

func cmdInteractive() {
	profiles, _ := getAllProfiles()
	if len(profiles) == 0 {
		cmdList()
		return
	}

	if isTerminalStdin() {
		choiceIdx := selectProfileInteractive(profiles)
		if choiceIdx == -1 {
			fmt.Println("Exited.")
			return
		}
		if choiceIdx >= 0 {
			cmdSwitch(profiles[choiceIdx].ProfileName)
			return
		}
		// choiceIdx == -2: raw mode unavailable, fall through to the plain text prompt
	}

	cmdList()
	fmt.Println(colorize("Select an account number to switch (or 'q' to quit):", ColorBold))
	fmt.Print(colorize("👉 Enter number: ", ColorCyan))

	reader := bufio.NewReader(os.Stdin)
	input, _ := reader.ReadString('\n')
	choice := strings.TrimSpace(input)

	if choice == "" || strings.ToLower(choice) == "q" || strings.ToLower(choice) == "quit" || strings.ToLower(choice) == "exit" {
		fmt.Println("Exited.")
		return
	}

	if idx, err := strconv.Atoi(choice); err == nil {
		if idx >= 1 && idx <= len(profiles) {
			cmdSwitch(profiles[idx-1].ProfileName)
			return
		}
	}

	for _, p := range profiles {
		if strings.EqualFold(p.ProfileName, choice) {
			cmdSwitch(p.ProfileName)
			return
		}
	}

	fmt.Println(colorize("❌ Invalid choice.", ColorRed))
}

func cmdLoginNew(name string) {
	if err := ensureDirs(); err != nil {
		fmt.Printf("Error creating directory: %v\n", err)
		return
	}

	reader := bufio.NewReader(os.Stdin)
	if name == "" {
		fmt.Print("Enter profile name for the new account: ")
		input, _ := reader.ReadString('\n')
		name = strings.TrimSpace(input)
	}

	name = sanitizeName(name)
	if name == "" {
		fmt.Println(colorize("❌ Invalid profile name.", ColorRed))
		return
	}

	paths := getPaths()
	tempActiveBak := filepath.Join(paths.CLIHome, fmt.Sprintf("active_before_new_%d", time.Now().Unix()))

	// Backup current token file & current Keychain entry
	hadActiveFile := false
	if _, err := os.Stat(paths.TokenPath); err == nil {
		_ = copyFile(paths.TokenPath, tempActiveBak, 0600)
		hadActiveFile = true
	}
	keychainBackup := getKeychainPassword()

	// Defer restoration in case of interruption or cancellation
	loginCompleted := false
	cleanupRollback := func() {
		if !loginCompleted {
			if hadActiveFile {
				_ = copyFile(tempActiveBak, paths.TokenPath, 0600)
				_ = os.Remove(tempActiveBak)
			}
			if keychainBackup != "" {
				_ = setKeychainPassword(keychainBackup)
			}
		}
	}
	defer cleanupRollback()

	// Catch OS signals during login wizard to ensure rollback runs even on Ctrl+C
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigChan
		cleanupRollback()
		fmt.Println("\n" + colorize("Login cancelled. Previous account restored.", ColorYellow))
		os.Exit(1)
	}()
	defer signal.Stop(sigChan)

	// Temporarily clear credentials so agy starts genuine Google login
	_ = os.Remove(paths.TokenPath)
	_ = deleteKeychainPassword()

	fmt.Println()
	fmt.Println(colorize(fmt.Sprintf("🔑 STARTING LOGIN FOR PROFILE: %s", strings.ToUpper(name)), ColorBold+ColorCyan))
	fmt.Println("Launching `agy` to start Google browser authentication...")
	fmt.Printf("Once authentication finishes in your browser, type %s inside agy to complete.\n\n", colorize("/exit", ColorYellow))

	cmd := exec.Command("agy")
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		fmt.Println(colorize("⚠️  agy session ended or was interrupted.", ColorYellow))
	}

	newKeychain := getKeychainPassword()
	hasNewKeychain := (newKeychain != "")
	hasFile := false
	if fi, err := os.Stat(paths.TokenPath); err == nil && fi.Size() > 0 {
		hasFile = true
	}

	if hasFile || hasNewKeychain {
		targetPath := filepath.Join(paths.ProfilesDir, name+".json")
		email := "N/A"

		if hasFile {
			// Token file on disk was written by agy and contains the full OIDC id_token
			_ = copyFile(paths.TokenPath, targetPath, 0600)
			info, _ := readTokenInfo(paths.TokenPath)
			if info != nil {
				email = info.Email
			}
			// Sync keychain from file
			var tokFile OAuthTokenFile
			data, _ := os.ReadFile(paths.TokenPath)
			if err := json.Unmarshal(data, &tokFile); err == nil {
				_ = syncKeychainFromTokenFile(tokFile, email)
			}
		} else if hasNewKeychain {
			// agy wrote to Keychain only
			tokFile, emailFromKeyring, err := parseKeychainToken(newKeychain)
			if err == nil && tokFile != nil {
				data, _ := json.MarshalIndent(tokFile, "", "  ")
				_ = os.WriteFile(targetPath, data, 0600)
				_ = os.WriteFile(paths.TokenPath, data, 0600)
				email = emailFromKeyring
			}
		}

		// Verify account status with Google before finalizing profile
		fmt.Print(colorize("🔍 Verifying account status with Google...", ColorDim))
		ctxCheck, cancelCheck := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancelCheck()
		q := fetchProfileQuota(ctxCheck, targetPath)
		if q.Err != nil && strings.Contains(q.Err.Error(), "Verify your account") {
			fmt.Println()
			fmt.Println(colorize("❌ Account rejected: Google requires security verification (\"Verify your account\").", ColorBold+ColorRed))
			fmt.Println(colorize("   Please open your browser, complete Google's verification checkpoint, and try again.", ColorYellow))
			_ = os.Remove(targetPath)
			return
		}
		if q.Err == nil {
			fmt.Println(colorize(" ✓ Account healthy", ColorGreen))
		} else {
			fmt.Printf(colorize(" (Notice: %v)\n", ColorYellow), q.Err)
		}

		_ = os.WriteFile(paths.CurrentFile, []byte(name), 0600)
		loginCompleted = true
		if hadActiveFile {
			_ = os.Remove(tempActiveBak)
		}

		fmt.Println()
		fmt.Println(colorize(fmt.Sprintf("🎉 Successfully logged in and saved profile '%s'!", name), ColorBold+ColorGreen))
		fmt.Printf("   Email: %s\n\n", colorize(email, ColorCyan))
	} else {
		fmt.Println(colorize("❌ Login was not completed. Restoring previous account...", ColorRed))
	}
}

func cmdRemove(name string) {
	name = sanitizeName(name)
	paths := getPaths()
	target := filepath.Join(paths.ProfilesDir, name+".json")

	if _, err := os.Stat(target); os.IsNotExist(err) {
		fmt.Println(colorize(fmt.Sprintf("❌ Profile not found: %s", name), ColorRed))
		return
	}

	fmt.Printf("Are you sure you want to delete profile '%s'? [y/N]: ", name)
	reader := bufio.NewReader(os.Stdin)
	confirm, _ := reader.ReadString('\n')
	if strings.ToLower(strings.TrimSpace(confirm)) == "y" {
		_ = os.Remove(target)
		clearProfileCooldown(name)

		// Remove .current if it points to the deleted profile to prevent stale reference
		if b, err := os.ReadFile(paths.CurrentFile); err == nil {
			if strings.TrimSpace(string(b)) == name {
				_ = os.Remove(paths.CurrentFile)
			}
		}

		fmt.Println(colorize(fmt.Sprintf("🗑️  Deleted profile '%s'.", name), ColorGreen))
	} else {
		fmt.Println("Cancelled.")
	}
}

func cmdRename(oldName, newName string) {
	if err := ensureDirs(); err != nil {
		fmt.Printf("Error accessing directory: %v\n", err)
		return
	}

	oldName = sanitizeName(oldName)
	newName = sanitizeName(newName)

	if oldName == "" || newName == "" {
		fmt.Println(colorize("❌ Usage: agys rename <old_name> <new_name>", ColorRed))
		return
	}

	if strings.EqualFold(oldName, newName) {
		fmt.Println(colorize("ℹ️  Old and new profile names are identical.", ColorYellow))
		return
	}

	paths := getPaths()
	oldPath := filepath.Join(paths.ProfilesDir, oldName+".json")
	newPath := filepath.Join(paths.ProfilesDir, newName+".json")

	if _, err := os.Stat(oldPath); os.IsNotExist(err) {
		fmt.Println(colorize(fmt.Sprintf("❌ Profile '%s' not found.", oldName), ColorRed))
		cmdList()
		return
	}

	if _, err := os.Stat(newPath); err == nil {
		fmt.Println(colorize(fmt.Sprintf("❌ Profile '%s' already exists. Choose another name.", newName), ColorRed))
		return
	}

	if err := os.Rename(oldPath, newPath); err != nil {
		fmt.Printf(colorize("❌ Failed to rename profile: %v\n", ColorRed), err)
		return
	}

	// Update .current if this was the active profile
	if b, err := os.ReadFile(paths.CurrentFile); err == nil {
		if strings.TrimSpace(string(b)) == oldName {
			_ = os.WriteFile(paths.CurrentFile, []byte(newName), 0600)
		}
	}

	// Migrate cooldown entry if exists
	cooldowns := loadCooldowns()
	if exp, exists := cooldowns[oldName]; exists {
		delete(cooldowns, oldName)
		cooldowns[newName] = exp
		saveCooldowns(cooldowns)
	}

	fmt.Println()
	fmt.Println(colorize(fmt.Sprintf("✅ Profile renamed from '%s' to '%s' successfully!", oldName, newName), ColorBold+ColorGreen))
	fmt.Println()
}

func cmdCooldown(args []string) {
	if len(args) == 0 {
		cooldowns := loadCooldowns()
		if len(cooldowns) == 0 {
			fmt.Println(colorize("No profiles are currently in cooldown.", ColorGreen))
			return
		}
		fmt.Println(colorize("🟡 Cooldown Profiles:", ColorBold+ColorYellow))
		for name, exp := range cooldowns {
			rem := time.Until(time.Unix(exp, 0))
			fmt.Printf("   - %s: %dm remaining\n", name, int(rem.Minutes()))
		}
		fmt.Println("\nTo clear: " + colorize("agys cooldown clear", ColorCyan))
		return
	}

	if args[0] == "clear" || args[0] == "reset" {
		clearAllCooldowns()
		fmt.Println(colorize("✅ Cleared all cooldowns! All profiles are now marked Ready.", ColorGreen))
	} else {
		clearProfileCooldown(args[0])
		fmt.Println(colorize(fmt.Sprintf("✅ Cleared cooldown for profile '%s'.", args[0]), ColorGreen))
	}
}

func cmdInstall() {
	execPath, err := os.Executable()
	if err != nil {
		fmt.Printf("Error resolving executable path: %v\n", err)
		return
	}

	dirs := []string{
		"/opt/homebrew/bin",
		filepath.Join(os.Getenv("HOME"), ".local", "bin"),
		"/usr/local/bin",
	}

	installed := false
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			continue
		}

		targetAgys := filepath.Join(dir, "agys")
		legacyAgySwitch := filepath.Join(dir, "agy-switch")

		_ = os.Remove(targetAgys)
		_ = os.Remove(legacyAgySwitch)

		if err := os.Symlink(execPath, targetAgys); err == nil {
			fmt.Println(colorize(fmt.Sprintf("✅ Global shortcut installed at: %s", targetAgys), ColorBold+ColorGreen))
			fmt.Printf("👉 You can now run '%s' from any terminal session.\n", colorize("agys", ColorCyan))
			installed = true
			break
		}
	}

	if !installed {
		fmt.Println(colorize("⚠️  Could not create symlink in system bin directory.", ColorYellow))
	}
}

func printHelp() {
	fmt.Println(`agys - Fast & lightweight multi-account manager & auto-failover runner for Google Antigravity CLI

RUN & CODE:
  agys run [args...]           Run agy with auto-switch & context resume on rate limits (429)
  agys conv [dir]              Interactive picker (↑/↓) to select & resume conversations

ACCOUNTS & QUOTAS:
  agys status                  View all accounts, real-time quotas, 5h cycles & Weekly Caps (alias: agys ls)
  agys <profile>               Instantly switch to the specified profile
  agys next                    Auto-switch to the optimal account (smart burn & balance)
  agys                         Interactive menu to choose and switch accounts

MANAGEMENT:
  agys login [name]            Log in to a new Google account and save profile
  agys save [name]             Save current active session as a profile
  agys rename <old> <new>      Rename a saved profile
  agys remove <name>           Delete a profile
  agys export [file]           Export all saved profiles to a portable JSON bundle
  agys import <file>           Import profiles from a bundle (--overwrite to replace existing)
  agys cooldown [clear]        View or reset profile cooldowns

UTILITY:
  agys install                 Install global command shortcut
  agys update                  Update agys to the latest GitHub release
  agys version                 Show current installed version
  agys help                    Show this help message`)
}

// cmdQuotaRaw dumps the raw retrieveUserQuotaSummary response for debugging
// (optionally for a single profile name).
func cmdQuotaRaw(args []string) {
	profiles, _ := getAllProfiles()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, p := range profiles {
		if len(args) > 0 && p.ProfileName != args[0] {
			continue
		}
		fmt.Printf("=== %s ===\n", p.ProfileName)
		out, err := fetchRawQuotaSummary(ctx, p.FilePath)
		if err != nil {
			fmt.Println("error:", err)
			continue
		}
		fmt.Println(out)
	}
}

func main() {
	args := os.Args[1:]

	if len(args) == 0 {
		cmdInteractive()
		return
	}

	switch args[0] {
	case "status", "ls", "list":
		cmdCurrent()
	case "next", "burn":
		cmdNext()
	case "run":
		cmdRun(args[1:])
	case "conv", "conversations", "chats":
		cmdConversations(args[1:])
	case "switch":
		if len(args) < 2 {
			fmt.Println(colorize("❌ Please provide profile name: agys switch <name>", ColorRed))
			return
		}
		cmdSwitch(args[1])
	case "login":
		name := ""
		if len(args) > 1 {
			name = args[1]
		}
		cmdLoginNew(name)
	case "save":
		name := ""
		if len(args) > 1 {
			name = args[1]
		}
		cmdSave(name)
	case "rename":
		if len(args) < 3 {
			fmt.Println(colorize("❌ Please specify both old and new names: agys rename <old> <new>", ColorRed))
			return
		}
		cmdRename(args[1], args[2])
	case "remove":
		if len(args) < 2 {
			fmt.Println(colorize("❌ Please provide profile name: agys remove <name>", ColorRed))
			return
		}
		cmdRemove(args[1])
	case "export":
		cmdExport(args[1:])
	case "import":
		cmdImport(args[1:])
	case "update", "upgrade":
		cmdUpdate()
	case "version", "--version", "-v":
		cmdVersion()
	case "install":
		cmdInstall()
	case "cooldown":
		cmdCooldown(args[1:])
	case "quota-raw":
		cmdQuotaRaw(args[1:])
	case "help", "--help", "-h":
		printHelp()
	default:
		if strings.HasPrefix(args[0], "-") {
			fmt.Printf("Unknown flag: %s\n\n", args[0])
			printHelp()
			os.Exit(1)
		}
		// Shortcut syntax: `agys <profile_name>`
		cmdSwitch(args[0])
	}
}
