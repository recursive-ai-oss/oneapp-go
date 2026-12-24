package kit

// The named values of the components' parameters. A template may write the
// value itself (Variant="outline"); the zero value is each component's default.

// ButtonVariant is the look of a Button or Badge.
type ButtonVariant string

// Size is the size of a component; each says which sizes it has.
type Size string

// TextAlign is where the text of a table column sits.
type TextAlign string

// The values of TextAlign.
const (
	TextStart  TextAlign = ""
	TextCenter TextAlign = "center"
	TextEnd    TextAlign = "right"
)

// AddonAlign is where an InputGroupAddon sits.
type AddonAlign string

// The values of AddonAlign.
const (
	AddonInlineStart AddonAlign = "inline-start"
	AddonInlineEnd   AddonAlign = "inline-end"
	AddonBlockStart  AddonAlign = "block-start"
	AddonBlockEnd    AddonAlign = "block-end"
)

// Orientation is the axis a component is laid out along.
type Orientation string

// The values of Orientation.
const (
	Horizontal Orientation = "horizontal"
	Vertical   Orientation = "vertical"
	Responsive Orientation = "responsive"
)

// Direction is the reading direction.
type Direction string

// The values of Direction.
const (
	LTR Direction = "ltr"
	RTL Direction = "rtl"
)

// ToastVariant is the look of a Toast.
type ToastVariant string

// UpdateState is what an UpdateBanner shows.
type UpdateState string

// AttachmentState is the state of an Attachment.
type AttachmentState string

// The values of AttachmentState.
const (
	AttachmentDone       AttachmentState = "done"
	AttachmentIdle       AttachmentState = "idle"
	AttachmentUploading  AttachmentState = "uploading"
	AttachmentProcessing AttachmentState = "processing"
	AttachmentError      AttachmentState = "error"
)

// TraceStatus is how a traced step stands.
type TraceStatus string

// The values of TraceStatus.
const (
	TraceDone    TraceStatus = "done"
	TraceRunning TraceStatus = "running"
	TraceError   TraceStatus = "error"
	TracePending TraceStatus = "pending"
)

// ChartKind is the sort of a Chart.
type ChartKind string

// The values of ChartKind.
const (
	ChartArea  ChartKind = "area"
	ChartBar   ChartKind = "bar"
	ChartLine  ChartKind = "line"
	ChartPie   ChartKind = "pie"
	ChartDonut ChartKind = "donut"
)

// ChartCurve is how a Chart joins its points.
type ChartCurve string

// The values of ChartCurve.
const (
	CurveSmooth ChartCurve = "smooth"
	CurveLinear ChartCurve = "linear"
	CurveStep   ChartCurve = "step"
)

// DialogKind is the shape of a Dialog.
type DialogKind string

// The values of DialogKind.
const (
	DialogCentred DialogKind = ""
	DialogSheet   DialogKind = "sheet"
	DialogDrawer  DialogKind = "drawer"
)

// PaginationKind is what a PaginationLink stands for.
type PaginationKind string

// The values of PaginationKind.
const (
	PaginationPage     PaginationKind = "page"
	PaginationPrevious PaginationKind = "previous"
	PaginationNext     PaginationKind = "next"
)

// EditorMode is how a MarkdownEditor is sized.
type EditorMode string

// The values of EditorMode.
const (
	EditorFilling  EditorMode = "filling"
	EditorAutosize EditorMode = "autosize"
)

// AlertVariant is the look of an Alert.
type AlertVariant string

// The values of AlertVariant.
const (
	AlertDefault     AlertVariant = "default"
	AlertDestructive AlertVariant = "destructive"
)

// BubbleVariant is the look of a Bubble.
type BubbleVariant string

// The values of BubbleVariant.
const (
	BubbleDefault     BubbleVariant = "default"
	BubbleSecondary   BubbleVariant = "secondary"
	BubbleMuted       BubbleVariant = "muted"
	BubbleTinted      BubbleVariant = "tinted"
	BubbleOutline     BubbleVariant = "outline"
	BubbleGhost       BubbleVariant = "ghost"
	BubbleDestructive BubbleVariant = "destructive"
)

// MarkerVariant is the look of a Marker.
type MarkerVariant string

// The values of MarkerVariant.
const (
	MarkerDefault   MarkerVariant = "default"
	MarkerBorder    MarkerVariant = "border"
	MarkerSeparator MarkerVariant = "separator"
)

// ItemVariant is the look of an Item.
type ItemVariant string

// The values of ItemVariant.
const (
	ItemDefault ItemVariant = "default"
	ItemOutline ItemVariant = "outline"
	ItemMuted   ItemVariant = "muted"
)

// MediaVariant is the frame of the media of an Item or Empty.
type MediaVariant string

// The values of MediaVariant.
const (
	MediaDefault MediaVariant = "default"
	MediaIcon    MediaVariant = "icon"
	MediaImage   MediaVariant = "image"
)

// TabsVariant is the look of a TabsList.
type TabsVariant string

// The values of TabsVariant.
const (
	TabsPill      TabsVariant = "default"
	TabsUnderline TabsVariant = "line"
)

// ToggleVariant is the look of a toggle or menu button.
type ToggleVariant string

// The values of ToggleVariant.
const (
	ToggleDefault ToggleVariant = "default"
	ToggleOutline ToggleVariant = "outline"
)

// SidebarVariant is the look of a SidebarPanel.
type SidebarVariant string

// The values of SidebarVariant.
const (
	SidebarDocked   SidebarVariant = "sidebar"
	SidebarFloating SidebarVariant = "floating"
)

// SidebarCollapse is what a collapsed SidebarPanel becomes.
type SidebarCollapse string

// The values of SidebarCollapse.
const (
	CollapseOffcanvas SidebarCollapse = "offcanvas"
	CollapseIcon      SidebarCollapse = "icon"
	CollapseNone      SidebarCollapse = "none"
)
