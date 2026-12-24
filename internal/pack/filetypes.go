package pack

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"slices"
	"strings"
)

// commonUTIs names the Apple types of the media types most programs open
// (Apple, "System-declared uniform type identifiers").
var commonUTIs = map[string]string{
	"text/plain":       "public.plain-text",
	"text/csv":         "public.comma-separated-values-text",
	"text/html":        "public.html",
	"text/markdown":    "net.daringfireball.markdown",
	"application/json": "public.json",
	"application/xml":  "public.xml",
	"text/xml":         "public.xml",
	"application/pdf":  "com.adobe.pdf",
	"image/png":        "public.png",
	"image/jpeg":       "public.jpeg",
}

// uti returns the Apple type identifier of d in the app id.
func (d DocumentType) uti(id string) string {
	switch {
	case d.UTI != "":
		return d.UTI
	case d.defines():
		return id + "." + strings.ToLower(strings.TrimPrefix(d.Extension, "."))
	}
	return commonUTIs[d.MimeType]
}

// checkUTIs refuses a type a macOS bundle cannot declare.
func (p *Project) checkUTIs() error {
	for i, d := range p.DocumentTypes {
		if d.uti(p.ID) == "" {
			return projectErr("invalid_document_type", "documentTypes[%d]: %s is a type the system defines; name its Apple identifier in \"uti\"", i, d.MimeType)
		}
	}
	return nil
}

func escapeXML(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// writePlistDocuments writes CFBundleDocumentTypes and, for the types the app
// defines, UTExportedTypeDeclarations (Apple, Information Property List).
func writePlistDocuments(b *bytes.Buffer, p *Project) {
	if len(p.DocumentTypes) == 0 {
		return
	}
	text := func(k, v string) { fmt.Fprintf(b, "<key>%s</key><string>%s</string>", k, escapeXML(v)) }
	b.WriteString("\t<key>CFBundleDocumentTypes</key>\n\t<array>\n")
	for _, d := range p.DocumentTypes {
		uti := d.uti(p.ID)
		if uti == "" {
			continue
		}
		rank := "Alternate"
		if d.defines() {
			rank = "Owner"
		}
		role := d.Role
		if role == "" {
			role = "Editor"
		}
		b.WriteString("\t<dict>")
		text("CFBundleTypeName", d.Description)
		text("CFBundleTypeRole", role)
		text("LSHandlerRank", rank)
		fmt.Fprintf(b, "<key>LSItemContentTypes</key><array><string>%s</string></array></dict>\n", escapeXML(uti))
	}
	b.WriteString("\t</array>\n")
	if !slices.ContainsFunc(p.DocumentTypes, DocumentType.defines) {
		return
	}
	b.WriteString("\t<key>UTExportedTypeDeclarations</key>\n\t<array>\n")
	for _, d := range p.DocumentTypes {
		if !d.defines() {
			continue
		}
		b.WriteString("\t<dict>")
		text("UTTypeIdentifier", d.uti(p.ID))
		text("UTTypeDescription", d.Description)
		b.WriteString("<key>UTTypeConformsTo</key><array><string>public.data</string></array>")
		fmt.Fprintf(b, "<key>UTTypeTagSpecification</key><dict><key>public.filename-extension</key><array><string>%s</string></array>",
			escapeXML(strings.TrimPrefix(d.Extension, ".")))
		text("public.mime-type", d.MimeType)
		b.WriteString("</dict></dict>\n")
	}
	b.WriteString("\t</array>\n")
}

// msixDocuments returns the file type associations of a package manifest, one
// per extension, each handing the program the file's path (Microsoft,
// "uap3:FileTypeAssociation").
func msixDocuments(types []DocumentType) string {
	var b strings.Builder
	for i, d := range types {
		// The name is lower case letters and digits, one per association.
		name := fmt.Sprintf("type%d%s", i, strings.ToLower(strings.TrimPrefix(d.Extension, ".")))
		fmt.Fprintf(&b, `        <uap3:Extension Category="windows.fileTypeAssociation"><uap3:FileTypeAssociation Name=%s Parameters="&quot;%%1&quot;"><uap:DisplayName>%s</uap:DisplayName><uap:SupportedFileTypes><uap:FileType ContentType=%s>%s</uap:FileType></uap:SupportedFileTypes></uap3:FileTypeAssociation></uap3:Extension>`+"\n",
			attr(name), escapeXML(d.Description), attr(d.MimeType), escapeXML(strings.ToLower(d.Extension)))
	}
	return b.String()
}

// documentSetup registers the file types of an install without a package for
// this user: a program id per extension, offered under "Open with", and the
// default only for an extension nobody has claimed (Microsoft, "Programmatic
// Identifiers"). Each program id is marked with the application id.
func documentSetup(id, exe string, types []DocumentType) string {
	var b strings.Builder
	for _, d := range types {
		ext := strings.ToLower(d.Extension)
		prog := id + ext
		key := `HKCU:\Software\Classes\` + prog
		extKey := psQuote(`HKCU:\Software\Classes\` + ext)
		b.WriteString("New-Item -Force -Path " + psQuote(key+`\shell\open\command`) + " | Out-Null\r\n" +
			"Set-ItemProperty -Path " + psQuote(key) + " -Name '(default)' -Value " + psQuote(d.Description) + "\r\n" +
			"Set-ItemProperty -Path " + psQuote(key) + " -Name 'OneAppInstall' -Value " + psQuote(id) + "\r\n" +
			"Set-ItemProperty -Path " + psQuote(key+`\shell\open\command`) + " -Name '(default)' -Value " + psQuote(`"`+exe+`" "%1"`) + "\r\n" +
			"if (-not (Test-Path " + extKey + ")) { New-Item -Path " + extKey + " | Out-Null }\r\n" +
			"if (-not (Test-Path " + psQuote(`HKLM:\Software\Classes\`+ext) + ") -and -not (Get-ItemProperty -Path " + extKey + ").'(default)') { Set-ItemProperty -Path " + extKey + " -Name '(default)' -Value " + psQuote(prog) + " }\r\n" +
			"New-Item -Path " + psQuote(`HKCU:\Software\Classes\`+ext+`\OpenWithProgids`) + " -ErrorAction SilentlyContinue | Out-Null\r\n" +
			"Set-ItemProperty -Path " + psQuote(`HKCU:\Software\Classes\`+ext+`\OpenWithProgids`) + " -Name " + psQuote(prog) + " -Value ''\r\n")
	}
	return b.String()
}

// documentRemoval deletes the program ids marked with the application id and
// what points at them.
func documentRemoval(id string) string {
	return `Get-ChildItem 'HKCU:\Software\Classes' -ErrorAction SilentlyContinue | Where-Object { $_.PSChildName.StartsWith(` + psQuote(id+".") + `) -and $_.GetValue('OneAppInstall') -eq ` + psQuote(id) + ` } | ForEach-Object {
  $prog = $_.PSChildName; $ext = 'HKCU:\Software\Classes\' + $prog.Substring(` + fmt.Sprint(len(id)) + `)
  if (Test-Path "$ext\OpenWithProgids") { Remove-ItemProperty -Path "$ext\OpenWithProgids" -Name $prog -ErrorAction SilentlyContinue }
  if ((Test-Path $ext) -and (Get-ItemProperty -Path $ext).'(default)' -eq $prog) { Remove-ItemProperty -Path $ext -Name '(default)' }
  Remove-Item -Recurse -Force $_.PSPath
}
`
}
