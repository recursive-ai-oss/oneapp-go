# Kit reference

Every component of [the kit](kit.md) and its parameters. What each parameter
takes is on [pkg.go.dev](https://pkg.go.dev/recursiveai.org/go/oneapp/kit).

| Component | Parameters |
|---|---|
| `Accordion` | `Sections`, `Value`, `Multiple`, `OpenValues`, `KeepOpen`, `OnChange` |
| `Alert` | `Title`, `Variant` |
| `AlertDescription` |  |
| `AlertDialog` | `Model`, `Label`, `LabelledBy`, `DescribedBy`, `MaxWidth`, `OnOpenChange` |
| `AlertTitle` |  |
| `AspectRatio` | `Ratio` |
| `Attachment` | `State`, `Size`, `Orientation` |
| `AttachmentAction` | `Label`, `OnClick` |
| `AttachmentActions` |  |
| `AttachmentContent` |  |
| `AttachmentDescription` |  |
| `AttachmentGroup` |  |
| `AttachmentMedia` |  |
| `AttachmentTitle` |  |
| `AttachmentTrigger` | `Label`, `OnClick` |
| `Avatar` | `ID`, `Src`, `Alt`, `Fallback`, `Size` |
| `Badge` | `ID`, `Variant` |
| `BarChart` | `Label`, `Data` |
| `Breadcrumb` | `Items`, `Label` |
| `BreadcrumbEllipsis` | `Label` |
| `BreadcrumbItem` |  |
| `BreadcrumbLink` | `ID`, `Href` |
| `BreadcrumbPage` |  |
| `BreadcrumbSeparator` |  |
| `Bubble` | `Variant`, `Align` |
| `BubbleButton` | `ID`, `OnClick` |
| `BubbleContent` |  |
| `BubbleGroup` |  |
| `BubbleReactions` | `Side`, `Align` |
| `Button` | `ID`, `Type`, `Variant`, `Size`, `Label`, `AriaHasPopup`, `AriaExpanded`, `AriaControls`, `DescribedBy`, `Disabled`, `OnClick` |
| `ButtonGroup` | `Orientation`, `Label` |
| `ButtonGroupSeparator` | `Orientation` |
| `ButtonGroupText` |  |
| `Calendar` | `Model`, `ID`, `Bordered`, `AutoFocus` |
| `Card` | `ID`, `Size` |
| `CardAction` |  |
| `CardContent` |  |
| `CardDescription` |  |
| `CardFooter` | `Orientation` |
| `CardHeader` |  |
| `CardTitle` |  |
| `Carousel` | `Label`, `Slides`, `Items`, `Loop`, `SlidesToShow`, `Orientation`, `OnSelect` |
| `Chart` | `ID`, `Kind`, `Caption`, `Categories`, `Series`, `Stacked`, `Curve`, `Dots`, `HideGrid`, `HideAxis`, `HideTooltip`, `ShowLegend`, `CenterValue`, `CenterLabel`, `ValuePrefix`, `ValueSuffix`, `Width`, `Height` |
| `Checkbox` | `ID`, `Checked`, `Disabled`, `Invalid`, `Label`, `OnChange` |
| `CodeBlock` | `Code`, `Title`, `Language`, `NoHighlight`, `LineNumbers`, `Wrap`, `Small`, `NoCopy`, `OnCopy` |
| `Collapsible` | `TriggerID`, `ContentID`, `Open`, `Disabled`, `OnOpenChange` |
| `Combobox` | `ID`, `Label`, `Placeholder`, `Items`, `Value`, `OnChange`, `Disabled`, `EmptyText`, `Width`, `OnOpenChange` |
| `Command` | `ID`, `InputID`, `Label`, `Placeholder`, `EmptyText`, `Items`, `Loop`, `Filter`, `OnSelect`, `OnSearchChange`, `OnChange` |
| `CommandDialog` | `Model`, `Label`, `InputID`, `Placeholder`, `MaxWidth`, `Items`, `OnSelect`, `OnOpenChange` |
| `ContextMenu` | `Label`, `Items`, `OnSelect`, `Model`, `Width`, `OnOpenChange` |
| `DataTable` | `Model`, `Columns`, `ID`, `Label`, `Width`, `Plain`, `Height`, `RowHeight`, `SortColumn`, `Descending`, `OnSort` |
| `DatePicker` | `Model`, `Placeholder`, `Format`, `Width`, `TriggerID`, `Label`, `Disabled`, `OnOpenChange` |
| `Dialog` | `Model`, `Role`, `Label`, `LabelledBy`, `DescribedBy`, `MaxWidth`, `Side`, `HideClose`, `KeepOpen`, `ID`, `Kind`, `OnOpenChange` |
| `DialogDescription` | `DialogID` |
| `DialogFooter` |  |
| `DialogHeader` |  |
| `DialogTitle` | `DialogID` |
| `DirectionProvider` | `Direction` |
| `Drawer` | `ID`, `Model`, `Side`, `MaxWidth`, `ShowClose`, `OnOpenChange` |
| `DropdownMenu` | `Model`, `Side`, `Align`, `SideOffset`, `Label`, `ID`, `OnOpenChange` |
| `DropdownMenuCheckboxItem` | `Text`, `Checked`, `OnSelect`, `Disabled`, `CloseOnSelect` |
| `DropdownMenuItem` | `Text`, `OnSelect`, `Disabled`, `Destructive`, `Inset`, `KeepOpen` |
| `DropdownMenuLabel` |  |
| `DropdownMenuRadioItem` | `Text`, `Checked`, `OnSelect`, `Disabled`, `CloseOnSelect` |
| `DropdownMenuSeparator` |  |
| `DropdownMenuShortcut` |  |
| `Empty` |  |
| `EmptyContent` |  |
| `EmptyDescription` |  |
| `EmptyHeader` |  |
| `EmptyMedia` | `Variant` |
| `EmptyTitle` |  |
| `Field` | `Orientation`, `Invalid`, `Disabled`, `For`, `Label`, `Description`, `Error` |
| `FieldContent` |  |
| `FieldDescription` |  |
| `FieldError` |  |
| `FieldGroup` |  |
| `FieldLabel` | `For` |
| `FieldLegend` |  |
| `FieldSeparator` |  |
| `FieldSet` |  |
| `FieldTitle` |  |
| `HoverCard` | `ID`, `Width`, `Open`, `OpenDelayMs`, `CloseDelayMs` |
| `Input` | `ID`, `Name`, `Type`, `Value`, `Placeholder`, `Label`, `DescribedBy`, `Disabled`, `ReadOnly`, `Required`, `Invalid`, `OnChange`, `OnSubmit` |
| `InputGroup` |  |
| `InputGroupAddon` | `Align` |
| `InputGroupButton` | `ID`, `Label`, `Variant`, `Size`, `Disabled`, `OnClick` |
| `InputGroupInput` | `ID`, `Type`, `Value`, `Placeholder`, `Label`, `Disabled`, `Invalid`, `OnChange` |
| `InputGroupText` |  |
| `InputGroupTextarea` | `ID`, `Value`, `Placeholder`, `Label`, `Disabled`, `Invalid`, `OnChange` |
| `InputOTP` | `ID`, `Length`, `Letters`, `Label`, `OnChange`, `OnComplete`, `Pattern`, `Groups`, `Value`, `Invalid`, `Disabled` |
| `Item` | `Variant`, `Size`, `Interactive` |
| `ItemActions` |  |
| `ItemContent` |  |
| `ItemDescription` |  |
| `ItemFooter` |  |
| `ItemGroup` |  |
| `ItemHeader` |  |
| `ItemMedia` | `Variant` |
| `ItemSeparator` |  |
| `ItemTitle` |  |
| `Kbd` |  |
| `KbdGroup` |  |
| `Label` | `For` |
| `MarkdownEditor` | `Value`, `Placeholder`, `ReadOnly`, `Source`, `Mode`, `SubmitOnEnter`, `SubmitOnModEnter`, `DebounceMs`, `Label`, `Clipboard`, `OnInput`, `OnChange`, `OnSubmit`, `OnUndoState`, `OnLink`, `OnFocus`, `OnBlur` |
| `Marker` | `Variant` |
| `MarkerContent` |  |
| `MarkerIcon` |  |
| `Menubar` | `Label`, `Menus`, `OnSelect` |
| `Message` | `Align` |
| `MessageAvatar` |  |
| `MessageContent` |  |
| `MessageFooter` |  |
| `MessageGroup` |  |
| `MessageHeader` |  |
| `MessageScroller` | `Label`, `Messages`, `Height`, `Model`, `NoFollow`, `ButtonLabel` |
| `NativeSelect` | `ID`, `Name`, `Value`, `Size`, `Label`, `Required`, `Invalid`, `Disabled`, `OnChange` |
| `NavigationMenu` | `Label`, `Items`, `OnChange`, `OnSelect` |
| `Pagination` | `Label` |
| `PaginationBar` | `ID`, `Page`, `Count`, `Siblings`, `Label`, `OnChange` |
| `PaginationContent` |  |
| `PaginationEllipsis` |  |
| `PaginationItem` |  |
| `PaginationLink` | `ID`, `Active`, `Disabled`, `Kind`, `Label`, `OnClick` |
| `Popover` | `Model`, `Side`, `Align`, `SideOffset`, `Width`, `Label`, `ID`, `Flush`, `NoAutoFocus`, `OnOpenChange` |
| `Progress` | `ID`, `Value`, `Max`, `Indeterminate`, `Label` |
| `Questionnaire` | `Label`, `Questions`, `SubmitLabel`, `OnSubmit` |
| `RadioGroup` | `Items`, `Value`, `Label`, `OnChange`, `Orientation` |
| `Resizable` | `Orientation`, `Size`, `Min`, `Max`, `Label`, `OnResize`, `HandleID`, `FirstID`, `SecondID`, `WithHandle`, `Width`, `Height` |
| `ScrollArea` | `ID`, `Width`, `Height`, `Orientation` |
| `SelectBox` | `Model`, `Placeholder`, `TriggerID`, `Label`, `TriggerText`, `Width`, `Disabled`, `Invalid` |
| `SelectGroup` |  |
| `SelectItem` | `Model`, `Value`, `Text`, `Disabled` |
| `SelectLabel` |  |
| `SelectSeparator` |  |
| `Separator` | `ID`, `Orientation`, `Decorative` |
| `Sheet` | `ID`, `Model`, `Side`, `MaxWidth`, `HideClose`, `OnOpenChange` |
| `SheetDescription` |  |
| `SheetFooter` |  |
| `SheetHeader` |  |
| `SheetTitle` |  |
| `Sidebar` | `Label`, `Items`, `Active`, `OnSelect`, `Key` |
| `SidebarContent` |  |
| `SidebarFooter` |  |
| `SidebarGroup` |  |
| `SidebarGroupAction` | `ID`, `Label`, `OnClick` |
| `SidebarGroupLabel` |  |
| `SidebarHeader` |  |
| `SidebarInput` | `ID`, `Placeholder`, `Label`, `OnChange` |
| `SidebarInset` |  |
| `SidebarMenu` |  |
| `SidebarMenuAction` | `ID`, `Label`, `OnClick` |
| `SidebarMenuBadge` |  |
| `SidebarMenuButton` | `ID`, `Active`, `Size`, `Variant`, `OnClick` |
| `SidebarMenuItem` |  |
| `SidebarMenuSub` |  |
| `SidebarPanel` | `ID`, `Model`, `Side`, `Variant`, `Collapsible`, `Width`, `WidthIcon` |
| `SidebarProvider` | `ID`, `Model`, `ShortcutKey`, `Width`, `Height` |
| `SidebarSeparator` |  |
| `SidebarTrigger` | `ID`, `Model` |
| `Skeleton` |  |
| `Slider` | `ID`, `Min`, `Max`, `Step`, `Value`, `Label`, `OnChange`, `Disabled` |
| `Spinner` | `Label` |
| `Switch` | `ID`, `Checked`, `Disabled`, `Size`, `Label`, `OnChange` |
| `Table` | `ID`, `Label` |
| `TableBody` |  |
| `TableCaption` |  |
| `TableCell` | `ID`, `Align`, `ColSpan`, `Medium` |
| `TableFooter` |  |
| `TableHead` | `ID`, `Scope`, `Width`, `Align`, `ColSpan` |
| `TableHeader` |  |
| `TableRow` | `ID`, `Selected` |
| `Tabs` | `Model` |
| `TabsContent` | `Model`, `Value`, `ID` |
| `TabsList` | `Model`, `Variant` |
| `TabsTrigger` | `Model`, `Value`, `ID`, `Disabled`, `Line` |
| `Textarea` | `ID`, `Name`, `Value`, `Placeholder`, `Label`, `DescribedBy`, `Disabled`, `ReadOnly`, `Required`, `Invalid`, `OnChange` |
| `Theme` | `Dark` |
| `Toaster` | `Model`, `Label` |
| `Toggle` | `ID`, `Pressed`, `Disabled`, `Variant`, `Size`, `Label`, `OnChange` |
| `ToggleGroup` | `ID`, `Label`, `Items`, `Value`, `OnChange`, `Single`, `Variant`, `Size`, `Orientation`, `Spacing`, `Joined` |
| `Tooltip` | `Text`, `ID`, `Side`, `Align`, `DelayMs`, `Disabled` |
| `Trace` |  |
| `TraceCollapsible` | `Title`, `Detail`, `Status`, `Open`, `OnOpenChange` |
| `TraceDescription` |  |
| `TraceLine` | `Status`, `Title` |
| `TypographyBlockquote` |  |
| `TypographyH1` |  |
| `TypographyH2` |  |
| `TypographyH3` |  |
| `TypographyH4` |  |
| `TypographyInlineCode` |  |
| `TypographyLarge` |  |
| `TypographyLead` |  |
| `TypographyList` |  |
| `TypographyMuted` |  |
| `TypographyP` |  |
| `TypographySmall` |  |
| `TypographyTable` |  |
| `UpdateBanner` | `State`, `Version`, `Progress`, `Message`, `OnAction`, `OnDismiss` |
| `VirtualList` | `Model`, `ID`, `Label`, `Height`, `RowHeight`, `Overscan`, `Bordered`, `Grid`, `Width` |
