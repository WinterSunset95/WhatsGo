package tui

import (
	"os"
	"path/filepath"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type ExplorerView struct {
	ui     *AppUI
	layout *tview.Flex

	parentDirList  *tview.List
	currentDirList *tview.List
	previewPane    *tview.TextView

	currentPath string // Tracks the absolute path of the directory we are viewing

	OnSelect func(filePath string)
	OnCancel func()
}

func NewExplorerView(ui *AppUI) *ExplorerView {
	v := &ExplorerView{
		ui: ui,
	}

	v.parentDirList = tview.NewList().ShowSecondaryText(false)
	v.parentDirList.SetBorder(true).SetTitle("Parent (<-)")

	v.currentDirList = tview.NewList().ShowSecondaryText(false)
	v.currentDirList.SetBorder(true).SetTitle("Current (-> or Enter)")
	v.currentDirList.SetHighlightFullLine(true)

	v.previewPane = tview.NewTextView().SetDynamicColors(true)
	v.previewPane.SetBorder(true).SetTitle("Preview")

	v.layout = tview.NewFlex().SetDirection(tview.FlexColumn).
		AddItem(v.parentDirList, 0, 1, false).
		AddItem(v.currentDirList, 0, 2, false).
		AddItem(v.previewPane, 0, 2, false)

	v.setupInput()

	// Start in the current working directory
	workingDir, _ := os.Getwd()
	v.loadDirectory(workingDir)

	return v
}

func (v *ExplorerView) setupInput() {
	// Global ESC catch for the explorer
	v.layout.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEsc {
			if v.OnCancel != nil {
				v.OnCancel()
			}
			return nil
		}
		return event
	})

	// Arrow key navigation on the active list
	v.currentDirList.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyLeft {
			// Navigate UP one directory level
			parentPath := filepath.Dir(v.currentPath)
			v.loadDirectory(parentPath)
			return nil
		}

		if event.Key() == tcell.KeyRight || event.Key() == tcell.KeyEnter {
			idx := v.currentDirList.GetCurrentItem()
			if idx < 0 {
				return event
			}
			
			entryName, _ := v.currentDirList.GetItemText(idx)
			targetPath := filepath.Join(v.currentPath, entryName)

			fileInfo, err := os.Stat(targetPath)
			if err != nil {
				return event
			}

			if fileInfo.IsDir() {
				// Navigate DOWN into the directory
				v.loadDirectory(targetPath)
			} else {
				// Trigger the callback with the selected file
				if v.OnSelect != nil {
					v.OnSelect(targetPath)
				}
			}
			return nil
		}
		return event
	})

	// Basic text preview when scrolling through files
	v.currentDirList.SetChangedFunc(func(index int, mainText string, secondaryText string, shortcut rune) {
		targetPath := filepath.Join(v.currentPath, mainText)
		fileInfo, err := os.Stat(targetPath)
		if err != nil || fileInfo.IsDir() {
			v.previewPane.SetText("")
			return
		}

		// Only read the first 1KB for preview to prevent massive lag on large binaries/videos
		file, err := os.Open(targetPath)
		if err == nil {
			defer file.Close()
			buf := make([]byte, 1024)
			n, _ := file.Read(buf)
			v.previewPane.SetText(string(buf[:n]))
		}
	})
}

func (v *ExplorerView) loadDirectory(dirPath string) {
	absPath, err := filepath.Abs(dirPath)
	if err != nil {
		return
	}
	v.currentPath = absPath
	v.currentDirList.SetTitle(" Current: " + filepath.Base(absPath) + " ")

	// Load Current Directory
	v.currentDirList.Clear()
	entries, _ := os.ReadDir(absPath)
	for _, e := range entries {
		prefix := "📄 "
		if e.IsDir() {
			prefix = "📁 "
		}
		v.currentDirList.AddItem(prefix+e.Name(), "", 0, nil)
	}

	// Load Parent Directory for context
	v.parentDirList.Clear()
	parentPath := filepath.Dir(absPath)
	v.parentDirList.SetTitle(" Parent: " + filepath.Base(parentPath) + " ")
	
	parentEntries, _ := os.ReadDir(parentPath)
	for _, e := range parentEntries {
		prefix := "📄 "
		if e.IsDir() {
			prefix = "📁 "
		}
		v.parentDirList.AddItem(prefix+e.Name(), "", 0, nil)
	}
}
