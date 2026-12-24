package pack

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestDocumentTypesOnEverySystem(t *testing.T) {
	p := &Project{ID: "org.example.notes", Name: "Notes", DocumentTypes: []DocumentType{
		{Extension: ".note", MimeType: "application/x-note", Description: "A <note>"},
		{Extension: ".txt", MimeType: "text/plain", Description: "Text", Role: "Viewer"},
	}, CameraUsage: "to scan", MicrophoneUsage: "to record"}
	plist := string(infoPlist(p, ""))
	for _, want := range []string{"CFBundleDocumentTypes", "<string>org.example.notes.note</string>", "<string>public.plain-text</string>",
		"<string>Viewer</string>", "UTExportedTypeDeclarations", "A &lt;note&gt;", "NSCameraUsageDescription", "NSMicrophoneUsageDescription"} {
		if !strings.Contains(plist, want) {
			t.Errorf("plist lacks %q", want)
		}
	}
	manifest := msixManifest(p, "org.example.notes", "1.0.0.0", "x64", "CN=A", "notes.exe")
	if err := xml.Unmarshal(manifest, new(struct{})); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(manifest), ">.note</uap:FileType>") || !strings.Contains(string(manifest), "windows.fileTypeAssociation") {
		t.Errorf("manifest declares no file type:\n%s", manifest)
	}
	if s := documentSetup(p.ID, `C:\a b\notes.exe`, p.DocumentTypes); !strings.Contains(s, "OpenWithProgids") {
		t.Error("no Open with entry")
	}
	if err := (&Project{ID: "a.b", DocumentTypes: []DocumentType{{Extension: ".x", MimeType: "audio/ogg"}}}).checkUTIs(); err == nil {
		t.Error("a system type with no identifier was accepted")
	}
}
