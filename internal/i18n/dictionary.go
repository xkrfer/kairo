package i18n

// Key identifies a translatable UI string.
type Key string

const (
	ApplyTile             Key = "collage.apply"
	RemoveTile            Key = "collage.remove"
	EditCollage           Key = "collage.edit"
	RestoreTile           Key = "collage.restore"
	CollageScale          Key = "collage.scale"
	HideStamp             Key = "capture.hideStamp"
	ShowStamp             Key = "capture.showStamp"
	AutoScroll            Key = "capture.autoScroll"
	PauseScroll           Key = "capture.pauseScroll"
	AutoPaused            Key = "capture.autoPaused"
	AutoUnavailable       Key = "capture.autoUnavailable"
	RecordArea            Key = "capture.recordArea"
	Arrange               Key = "shelf.arrange"
	AlignImage            Key = "shelf.align"
	CanvasColor           Key = "shelf.color"
	RepeatArea            Key = "capture.repeat"
	ManualTranslation     Key = "translate.manual"
	DelayFive             Key = "capture.delayFive"
	UnavailableKeys       Key = "settings.keysUnavailable"
	ScrollAcross          Key = "capture.scrollAcross"
	ScrollRight           Key = "capture.scrollRight"
	InspectSeam           Key = "capture.inspectSeam"
	DropJoin              Key = "capture.dropJoin"
	ResumeCapture         Key = "capture.resume"
	JoinRemoved           Key = "capture.joinRemoved"
	SeamHint              Key = "capture.seamHint"
	Spotlight             Key = "capture.spotlight"
	JoinGrid              Key = "shelf.grid"
	Gap                   Key = "shelf.gap"
	BatchOCR              Key = "shelf.ocr"
	RecentImages          Key = "capture.recent"
	ScreenshotCard        Key = "output.card"
	AdaptiveClipboard     Key = "output.adaptiveClipboard"
	AdaptiveClipboardHint Key = "output.adaptiveClipboardHint"
	ShowInFinder          Key = "output.finder"
	ReviewScan            Key = "ocr.incomplete"
	LanguageSettings      Key = "translate.languageSettings"
	Crop                  Key = "pin.crop"
	EditFirst             Key = "scroll.edit"
	ScrollAmbiguous       Key = "scroll.ambiguous"
	RawHistory            Key = "capture.rawHistory"
	RawHistoryHint        Key = "capture.rawHint"
	ImageBudget           Key = "capture.budget"
	ClearHistory          Key = "capture.clear"
	ExtraCapture          Key = "capture.extra"
	DelayCapture          Key = "capture.delay"
	QuickCapture          Key = "capture.quick"
	QuickSave             Key = "capture.quickSave"
	EditImage             Key = "pin.edit"
	AddShelf              Key = "pin.addShelf"
	Shelf                 Key = "pin.shelf"
	ShelfFull             Key = "pin.shelfFull"
	ShelfHint             Key = "pin.shelfHint"
	JoinDown              Key = "pin.joinDown"
	JoinAcross            Key = "pin.joinAcross"
	Watermark             Key = "capture.watermark"
	WatermarkHint         Key = "capture.watermarkHint"
	WatermarkPlaceholder  Key = "capture.watermarkPlaceholder"
	MoreGroupAnnotate     Key = "capture.more.annotate"
	MoreGroupCapture      Key = "capture.more.capture"
	ReplaceSelection      Key = "translate.replaceSelection"
	ReplaceFailed         Key = "translate.replaceFailed"
	// Tray menu and feedback.
	TrayCapture             Key = "tray.capture"
	TrayScreenshotTranslate Key = "tray.screenshotTranslate"
	TraySilentOCR           Key = "tray.silentOCR"

	TrayGrabTranslate        Key = "tray.grabTranslate"
	TrayScreenshotAI         Key = "tray.screenshotAI"
	TrayPreferences          Key = "tray.preferences"
	TrayPermissions          Key = "tray.permissions"
	TrayResetPinClickThrough Key = "tray.resetPinClickThrough"
	TrayClosePins            Key = "tray.closePins"
	TrayPinClipboard         Key = "tray.pinClipboard"
	TrayHidePins             Key = "tray.hidePins"
	TrayShowPins             Key = "tray.showPins"

	TrayQuit                   Key = "tray.quit"
	ToastOCRCopied             Key = "toast.ocrCopied"
	ToastImageUploaded         Key = "toast.imageUploaded"
	ToastUploadFailed          Key = "toast.uploadFailed"
	ToastUploadTimeout         Key = "toast.uploadTimeout"
	ToastUploadOnly            Key = "toast.uploadOnly"
	ToastCopyUploadFailed      Key = "toast.copyUploadFailed"
	ToastCopyUploadTimeout     Key = "toast.copyUploadTimeout"
	ActionUpload               Key = "action.upload"
	SettingsUpload             Key = "settings.upload"
	SettingsUploadEnable       Key = "settings.upload.enable"
	SettingsUploadDesc         Key = "settings.upload.description"
	SettingsUploadScript       Key = "settings.upload.script"
	SettingsUploadExample      Key = "settings.upload.example"
	SettingsUploadCheck        Key = "settings.upload.check"
	SettingsUploadHint         Key = "settings.upload.hint"
	SettingsUploadChecked      Key = "settings.upload.checked"
	SettingsUploadInvalid      Key = "settings.upload.invalid"
	SettingsUploadRunError     Key = "settings.upload.runError"
	SettingsUploadRequestError Key = "settings.upload.requestError"
	SettingsUploadProvider     Key = "settings.upload.provider"
	SettingsUploadCustom       Key = "settings.upload.custom"
	SettingsUploadEndpoint     Key = "settings.upload.endpoint"
	SettingsUploadEndpointHint Key = "settings.upload.endpointHint"
	SettingsUploadBucket       Key = "settings.upload.bucket"
	SettingsUploadBucketName   Key = "settings.upload.bucketName"
	SettingsUploadPrefix       Key = "settings.upload.prefix"
	SettingsUploadPrefixHint   Key = "settings.upload.prefixHint"
	SettingsUploadOptional     Key = "settings.upload.optional"
	SettingsUploadRegion       Key = "settings.upload.region"
	SettingsUploadRegionHint   Key = "settings.upload.regionHint"
	SettingsUploadPath         Key = "settings.upload.path"
	SettingsUploadS3Invalid    Key = "settings.upload.s3.invalid"
	SettingsUploadS3Required   Key = "settings.upload.s3.required"
	TrayStatusNoText           Key = "tray.status.noText"
	TrayStatusImageCopied      Key = "tray.status.imageCopied"
	TrayStatusImageSaved       Key = "tray.status.imageSaved"
	TrayStatusActionFailed     Key = "tray.status.actionFailed"
	TrayStatusClipboardEmpty   Key = "tray.status.clipboardEmpty"

	// Capture toolbar and tools.
	ToolSelect          Key = "tool.select"
	ToolRect            Key = "tool.rect"
	ToolEllipse         Key = "tool.ellipse"
	ToolArrow           Key = "tool.arrow"
	ToolLine            Key = "tool.line"
	ToolBrush           Key = "tool.brush"
	ToolText            Key = "tool.text"
	ToolMosaic          Key = "tool.mosaic"
	ToolBlur            Key = "tool.blur"
	ToolErase           Key = "tool.erase"
	ToolBackdrop        Key = "tool.backdrop"
	ToolHighlighter     Key = "tool.highlighter"
	ToolStep            Key = "tool.step"
	ToolRotateLeft      Key = "tool.rotateLeft"
	ToolRotateRight     Key = "tool.rotateRight"
	ToolColorCopied     Key = "tool.colorCopied"
	ToolCopyColorHint   Key = "tool.copyColorHint"
	ToolColorFormatHint Key = "tool.colorFormatHint"
	ToolRefreshed       Key = "tool.refreshed"
	ToolUndo            Key = "tool.undo"
	ToolRedo            Key = "tool.redo"
	ToolClear           Key = "tool.clear"
	ToolLabelWidth      Key = "tool.label.width"
	ToolLabelFont       Key = "tool.label.font"
	ToolTextPlaceholder Key = "tool.textPlaceholder"
	ToolScroll          Key = "tool.scroll"
	ToolMore            Key = "tool.more"
	ToolScrollCapturing Key = "tool.scroll.capturing"
	ToolScrollFinish    Key = "tool.scroll.finish"
	ToolScrollMiss      Key = "tool.scroll.miss"
	ToolScrollLimit     Key = "tool.scroll.limit"
	ToolScrollDone      Key = "tool.scroll.done"
	CopyTable           Key = "ocr.copyTable"
	CopyTSV             Key = "ocr.copyTSV"
	OCRCode             Key = "ocr.code"
	OCRProse            Key = "ocr.prose"
	OCRStats            Key = "ocr.stats"
	OCREditTranslate    Key = "ocr.editTranslate"
	OCROriginal         Key = "ocr.original"
	OCRHideOriginal     Key = "ocr.hideOriginal"
	OCRRetry            Key = "ocr.retry"
	OCRSendTo           Key = "ocr.sendTo"
	OCRPinImage         Key = "ocr.pinImage"
	OriginalLines       Key = "ocr.originalLines"
	MergeLines          Key = "ocr.mergeLines"
	SystemDictionary    Key = "translate.dictionary"
	NoDefinition        Key = "translate.noDefinition"
	MissingPack         Key = "translate.missingPack"
	TranslationOS       Key = "translate.requiresOS"
	UnsupportedPair     Key = "translate.unsupportedPair"
	ActionOCR           Key = "action.ocr"
	ActionQR            Key = "action.qr"
	NoQRCode            Key = "qr.empty"
	ActionTranslate     Key = "action.translate"
	ActionAI            Key = "action.ai"
	ActionPin           Key = "action.pin"
	ActionSave          Key = "action.save"
	ActionCopy          Key = "action.copy"
	ActionCancel        Key = "action.cancel"
	ActionRefresh       Key = "action.refresh"

	// Pin context menu.
	PinOCR          Key = "pin.ocr"
	PinTranslate    Key = "pin.translate"
	PinAI           Key = "pin.ai"
	PinZoomIn       Key = "pin.zoomIn"
	PinZoomOut      Key = "pin.zoomOut"
	PinZoomReset    Key = "pin.zoomReset"
	PinCompare      Key = "pin.compare"
	PinFit          Key = "pin.fit"
	PinOpacityUp    Key = "pin.opacityUp"
	PinOpacityDown  Key = "pin.opacityDown"
	PinClickThrough Key = "pin.clickThrough"
	PinRotateCW     Key = "pin.rotateCW"
	PinRotateCCW    Key = "pin.rotateCCW"
	PinFlipH        Key = "pin.flipH"
	PinFlipV        Key = "pin.flipV"
	PinThumbnail    Key = "pin.thumbnail"
	PinClose        Key = "pin.close"

	// Result panel.
	PanelPin               Key = "panel.pin"
	PanelUnpin             Key = "panel.unpin"
	PanelClose             Key = "panel.close"
	PanelCopy              Key = "panel.copy"
	PanelCopied            Key = "panel.copied"
	PanelExplain           Key = "panel.explain"
	PanelSummarize         Key = "panel.summarize"
	PanelPolish            Key = "panel.polish"
	PanelCode              Key = "panel.code"
	PanelOriginal          Key = "panel.original"
	PanelTranslation       Key = "panel.translation"
	PanelTargetAuto        Key = "panel.targetAuto"
	PanelTargetChinese     Key = "panel.targetChinese"
	PanelTargetEnglish     Key = "panel.targetEnglish"
	PanelTitleOCR          Key = "panel.title.ocr"
	PanelTitleTranslate    Key = "panel.title.translate"
	PanelTitleAI           Key = "panel.title.ai"
	PanelTitleSelection    Key = "panel.title.selection"
	PanelTitlePermissions  Key = "panel.title.permissions"
	PanelStreaming         Key = "panel.status.streaming"
	PanelThinking          Key = "panel.status.thinking"
	PanelTranslating       Key = "panel.status.translating"
	PanelRecognizing       Key = "panel.status.recognizing"
	PanelGenerating        Key = "panel.status.generating"
	PanelDone              Key = "panel.status.done"
	PanelOCRFailed         Key = "panel.status.ocrFailed"
	PanelNoText            Key = "panel.status.noText"
	PanelNoTextHint        Key = "panel.status.noTextHint"
	PanelCaptureFailed     Key = "panel.status.captureFailed"
	PanelNoDisplay         Key = "panel.status.noDisplay"
	PanelEncodeFailed      Key = "panel.status.encodeFailed"
	PanelModelFailed       Key = "panel.status.modelFailed"
	PanelTranslateFailed   Key = "panel.status.translateFailed"
	PanelNoSelection       Key = "panel.status.noSelection"
	PanelSaved             Key = "panel.status.saved"
	PanelNativeMissing     Key = "panel.status.nativeMissing"
	PanelPermissionGuide   Key = "panel.permissions.guide"
	PanelPermissionGranted Key = "panel.permissions.granted"
	PanelPermissionDenied  Key = "panel.permissions.denied"
	PanelBarcodes          Key = "panel.barcodes"
	PanelOpenInBrowser     Key = "panel.openInBrowser"
	PanelSpeak             Key = "panel.speak"
	PanelStop              Key = "panel.stop"
	PanelSpeakFailed       Key = "panel.status.speakFailed"
	PanelSpeechFallback    Key = "panel.status.speechFallback"
	PanelContinuousOCR     Key = "panel.continuousOCR"
	PanelContinueOCR       Key = "panel.continueOCR"

	PanelEngineFailed    Key = "panel.status.engineFailed"
	PanelRetry           Key = "panel.retry"
	PanelSwitchService   Key = "panel.switchService"
	PanelNoModels        Key = "panel.noModels"
	PanelOpenTranslation Key = "panel.openTranslation"
	PanelSelectionHint   Key = "panel.selectionHint"
	PanelUseScreenshot   Key = "panel.useScreenshot"
	TranslateAdd         Key = "settings.translate.add"
	TranslateRemove      Key = "settings.translate.remove"
	TranslateAdded       Key = "settings.translate.added"
	TranslateAllAdded    Key = "settings.translate.allAdded"
	TranslateMissing     Key = "settings.translate.missing"
	TranslateDuplicates  Key = "settings.translate.duplicates"
	TranslateCount       Key = "settings.translate.count"
	TranslateOne         Key = "settings.translate.one"

	// Preferences window.
	SettingsTitle                       Key = "settings.title"
	SettingsGeneral                     Key = "settings.general"
	SettingsModel                       Key = "settings.model"
	SettingsShortcuts                   Key = "settings.shortcuts"
	SettingsPermissions                 Key = "settings.permissions"
	SettingsLanguage                    Key = "settings.language"
	SettingsLanguageAuto                Key = "settings.language.auto"
	SettingsLanguageZhCN                Key = "settings.language.zhCN"
	SettingsLanguageEnglish             Key = "settings.language.english"
	SettingsPinOpacity                  Key = "settings.pinOpacity"
	SettingsProvider                    Key = "settings.provider"
	SettingsProviderOpenAI              Key = "settings.provider.openai"
	SettingsProviderResponses           Key = "settings.provider.responses"
	SettingsBaseURL                     Key = "settings.baseURL"
	SettingsTextModel                   Key = "settings.textModel"
	SettingsVisionModel                 Key = "settings.visionModel"
	SettingsTranslateTarget             Key = "settings.translateTarget"
	SettingsTargetAuto                  Key = "settings.target.auto"
	SettingsTargetZhCN                  Key = "settings.target.zhCN"
	SettingsTargetZhTW                  Key = "settings.target.zhTW"
	SettingsTargetEnglish               Key = "settings.target.english"
	SettingsTargetJA                    Key = "settings.target.ja"
	SettingsTargetKO                    Key = "settings.target.ko"
	SettingsTargetFR                    Key = "settings.target.fr"
	SettingsTargetDE                    Key = "settings.target.de"
	SettingsTargetES                    Key = "settings.target.es"
	SettingsTargetRU                    Key = "settings.target.ru"
	SettingsTargetPT                    Key = "settings.target.pt"
	SettingsTargetIT                    Key = "settings.target.it"
	SettingsTranslateModelPlaceholder   Key = "settings.translate.modelPlaceholder"
	SettingsDetectModels                Key = "settings.detectModels"
	SettingsDetecting                   Key = "settings.detecting"
	SettingsDetectedCount               Key = "settings.detectedCount"
	SettingsNoModels                    Key = "settings.noModels"
	SettingsDetectFailed                Key = "settings.detectFailed"
	SettingsTestAI                      Key = "settings.test.ai"
	SettingsTestSpeech                  Key = "settings.test.speech"
	SettingsCheckModel                  Key = "settings.test.model"
	SettingsCheckModelHint              Key = "settings.test.modelHint"
	SettingsCheckListHint               Key = "settings.test.listHint"
	SettingsSpeechSample                Key = "settings.test.sample"
	SettingsChecking                    Key = "settings.test.running"
	SettingsCheckOK                     Key = "settings.test.ok"
	SettingsSpeechPlayed                Key = "settings.test.played"
	SettingsCheckFailed                 Key = "settings.test.failed"
	SettingsSpeechFailed                Key = "settings.test.speechFailed"
	SettingsCheckAudio                  Key = "settings.test.audioFormat"
	SettingsCheckTimeout                Key = "settings.test.timeout"
	SettingsModelVision                 Key = "settings.model.vision"
	SettingsModelText                   Key = "settings.model.text"
	SettingsUseTextModel                Key = "settings.model.useText"
	SettingsUseVisionModel              Key = "settings.model.useVision"
	SettingsSave                        Key = "settings.save"
	SettingsSaved                       Key = "settings.saved"
	SettingsSaveFailed                  Key = "settings.saveFailed"
	SettingsCredentialsLocked           Key = "settings.credentials.locked"
	SettingsCredentialsImport           Key = "settings.credentials.import"
	SettingsCredentialsRetained         Key = "settings.credentials.retained"
	SettingsShortcutCapture             Key = "settings.shortcut.capture"
	SettingsShortcutScreenshotTranslate Key = "settings.shortcut.screenshotTranslate"
	SettingsShortcutSilentOCR           Key = "settings.shortcut.silentOCR"
	SettingsShortcutGrabTranslate       Key = "settings.shortcut.grabTranslate"

	SettingsShortcutScreenshotAI        Key = "settings.shortcut.screenshotAI"
	SettingsShortcutPinFromClipboard    Key = "settings.shortcut.pinFromClipboard"
	SettingsShortcutTogglePins          Key = "settings.shortcut.togglePins"
	SettingsShortcutCaptions            Key = "settings.shortcut.captions"
	SettingsShortcutCaptionPause        Key = "settings.shortcut.captionPause"
	SettingsShortcutCaptionLock         Key = "settings.shortcut.captionLock"
	SettingsShortcutCaptionMode         Key = "settings.shortcut.captionMode"
	SettingsShortcutInvalid             Key = "settings.shortcut.invalid"
	SettingsShortcutConflict            Key = "settings.shortcut.conflict"
	SettingsShortcutHint                Key = "settings.shortcut.hint"
	SettingsPermissionScreenRecording   Key = "settings.permission.screenRecording"
	SettingsPermissionAccessibility     Key = "settings.permission.accessibility"
	SettingsPermissionGranted           Key = "settings.permission.granted"
	SettingsPermissionNotGranted        Key = "settings.permission.notGranted"
	SettingsPermissionRefresh           Key = "settings.permission.refresh"
	SettingsPermissionRefreshing        Key = "settings.permission.refreshing"
	SettingsPermissionOpenScreen        Key = "settings.permission.openScreen"
	SettingsPermissionOpenAccessibility Key = "settings.permission.openAccessibility"
	SettingsPermissionFailed            Key = "settings.permission.failed"
	SettingsPinFollowSpaces             Key = "settings.pinFollowSpaces"
	SettingsActions                     Key = "settings.actions"
	SettingsActionsBuiltin              Key = "settings.actions.builtin"
	SettingsActionsCustom               Key = "settings.actions.custom"
	SettingsActionsBuiltinHint          Key = "settings.actions.builtinHint"
	SettingsActionAdd                   Key = "settings.action.add"
	SettingsActionName                  Key = "settings.action.name"
	SettingsActionPrompt                Key = "settings.action.prompt"
	SettingsActionSupportsText          Key = "settings.action.supportsText"
	SettingsActionSupportsImage         Key = "settings.action.supportsImage"
	SettingsActionShortcut              Key = "settings.action.shortcut"
	SettingsActionDelete                Key = "settings.action.delete"
	SettingsActionNamePlaceholder       Key = "settings.action.namePlaceholder"
	SettingsActionPromptPlaceholder     Key = "settings.action.promptPlaceholder"
	SettingsActionShortcutPlaceholder   Key = "settings.action.shortcutPlaceholder"
	SettingsActionErrorName             Key = "settings.action.error.name"
	SettingsActionErrorPrompt           Key = "settings.action.error.prompt"
	SettingsActionErrorShortcutFormat   Key = "settings.action.error.shortcutFormat"
	SettingsActionErrorShortcutConflict Key = "settings.action.error.shortcutConflict"
	SettingsActionErrorSave             Key = "settings.action.error.save"
	SettingsLaunchAtLogin               Key = "settings.launchAtLogin"
	SettingsTranslationEngines          Key = "settings.translationEngines"
	SettingsTranslationEnginesHint      Key = "settings.translationEngines.hint"
	SettingsEngineAdd                   Key = "settings.engine.add"
	SettingsEngineName                  Key = "settings.engine.name"
	SettingsEngineType                  Key = "settings.engine.type"
	SettingsEngineBaseURL               Key = "settings.engine.baseURL"
	SettingsEngineModel                 Key = "settings.engine.model"
	SettingsEngineEnabled               Key = "settings.engine.enabled"
	SettingsEngineDelete                Key = "settings.engine.delete"
	SettingsEngineKey                   Key = "settings.engine.key"
	SettingsEngineKeyConfigured         Key = "settings.engine.key.configured"
	SettingsEngineKeyNotConfigured      Key = "settings.engine.key.notConfigured"
	SettingsEngineKeySet                Key = "settings.engine.key.set"
	SettingsEngineKeyClear              Key = "settings.engine.key.clear"
	SettingsEngineKeyPlaceholder        Key = "settings.engine.key.placeholder"
	SettingsEngineKeySaved              Key = "settings.engine.key.saved"
	SettingsEngineKeyCleared            Key = "settings.engine.key.cleared"
	SettingsEngineKeyFailed             Key = "settings.engine.key.failed"
	SettingsEngineNamePlaceholder       Key = "settings.engine.name.placeholder"
	SettingsEngineErrorName             Key = "settings.engine.error.name"
	SettingsEngineErrorType             Key = "settings.engine.error.type"
	SettingsEngineErrorDuplicate        Key = "settings.engine.error.duplicate"
	SettingsEngineTypeOpenAI            Key = "settings.engine.type.openai"
	SettingsEngineTypeResponses         Key = "settings.engine.type.responses"
	SettingsSearchPlaceholder           Key = "settings.search.placeholder"
	SettingsGroupBasics                 Key = "settings.group.basics"
	SettingsGroupCapture                Key = "settings.group.capture"
	SettingsGroupTools                  Key = "settings.group.tools"
	SettingsGroupOther                  Key = "settings.group.other"
	SettingsGeneralPin                  Key = "settings.general.pin"
	SettingsPinOpacityDesc              Key = "settings.pinOpacity.desc"
	SettingsPinFollowSpacesDesc         Key = "settings.pinFollowSpaces.desc"
	SettingsLaunchAtLoginDesc           Key = "settings.launchAtLogin.desc"
	SettingsLoginOpen                   Key = "settings.launchAtLogin.open"
	SettingsLoginApproval               Key = "settings.launchAtLogin.approval"
	SettingsLoginUnavailable            Key = "settings.launchAtLogin.unavailable"
	SettingsLoginNotFound               Key = "settings.launchAtLogin.notFound"
	SettingsLoginLegacy                 Key = "settings.launchAtLogin.legacy"
	SettingsLoginFailed                 Key = "settings.launchAtLogin.failed"
	SettingsLoginMigrationFailed        Key = "settings.launchAtLogin.migrationFailed"
	SettingsModelService                Key = "settings.model.service"
	SettingsModelDefaults               Key = "settings.model.defaults"
	SettingsModelDetectDesc             Key = "settings.model.detectDesc"
	SettingsPermissionScreenDesc        Key = "settings.permission.screenDesc"
	SettingsPermissionAccessibilityDesc Key = "settings.permission.accessibilityDesc"
	SettingsPermissionOpen              Key = "settings.permission.open"
	SettingsPermissionGrant             Key = "settings.permission.grant"
	SettingsBackup                      Key = "settings.backup"
	BackupExport                        Key = "backup.export"
	BackupExportTitle                   Key = "backup.exportTitle"
	BackupExportHint                    Key = "backup.exportHint"
	BackupExportButton                  Key = "backup.exportButton"
	BackupModels                        Key = "backup.models"
	BackupSelectAll                     Key = "backup.selectAll"
	BackupDeselectAll                   Key = "backup.deselectAll"
	BackupExclusions                    Key = "backup.exclusions"
	BackupExcludedItems                 Key = "backup.excludedItems"
	BackupImport                        Key = "backup.import"
	BackupFile                          Key = "backup.file"
	BackupImportHint                    Key = "backup.importHint"
	BackupChoose                        Key = "backup.choose"
	BackupConfirm                       Key = "backup.confirm"
	BackupConfirmDetail                 Key = "backup.confirmDetail"
	BackupExported                      Key = "backup.exported"
	BackupImported                      Key = "backup.imported"
	BackupExportFailed                  Key = "backup.exportFailed"
	BackupImportFailed                  Key = "backup.importFailed"
	SettingsAbout                       Key = "settings.about"
	SettingsAboutTagline                Key = "settings.about.tagline"
	SettingsAboutLinks                  Key = "settings.about.links"
	SettingsAboutGitHub                 Key = "settings.about.github"
	SettingsAboutLicense                Key = "settings.about.license"
	SettingsAboutVersion                Key = "settings.about.version"
	SettingsProviders                   Key = "settings.providers"
	SettingsProviderAdd                 Key = "settings.provider.add"
	SettingsProviderDelete              Key = "settings.provider.delete"
	SettingsProviderName                Key = "settings.provider.name"
	SettingsProviderNamePlaceholder     Key = "settings.provider.name.placeholder"
	SettingsProviderModels              Key = "settings.provider.models"
	SettingsProviderModelAdd            Key = "settings.provider.model.add"
	SettingsProviderModelPlaceholder    Key = "settings.provider.model.placeholder"
	SettingsProviderModelVision         Key = "settings.provider.model.vision"
	SettingsProviderErrorName           Key = "settings.provider.error.name"
	SettingsProviderHint                Key = "settings.provider.hint"
	SettingsProvidersEmpty              Key = "settings.providers.empty"
	SettingsProvidersEmptyTitle         Key = "settings.providers.empty.title"
	SettingsTranslateHeroDesc           Key = "settings.translate.heroDesc"
	SettingsOCRHeroDesc                 Key = "settings.ocr.heroDesc"
	SettingsActionsEmpty                Key = "settings.actions.empty"
	SettingsShortcutsReset              Key = "settings.shortcuts.reset"
	SettingsAppearance                  Key = "settings.appearance"
	SettingsAppearanceSystem            Key = "settings.appearance.system"
	SettingsAppearanceLight             Key = "settings.appearance.light"
	SettingsAppearanceDark              Key = "settings.appearance.dark"
	SettingsModelsSelectPlaceholder     Key = "settings.models.selectPlaceholder"
	SettingsModelsSelectedCount         Key = "settings.models.selectedCount"
	SettingsModelsSearchPlaceholder     Key = "settings.models.searchPlaceholder"
	SettingsTranslate                   Key = "settings.translate"
	SettingsTranslateEngine             Key = "settings.translate.engine"
	SettingsTranslateEngineDesc         Key = "settings.translate.engine.desc"
	SettingsTranslateSystem             Key = "settings.translate.system"
	SettingsTranslateHint               Key = "settings.translate.hint"
	SettingsOCR                         Key = "settings.ocr"
	SettingsOCREngine                   Key = "settings.ocr.engine"
	SettingsOCREngineDesc               Key = "settings.ocr.engine.desc"
	SettingsOCRSystem                   Key = "settings.ocr.system"
	SettingsOCRHint                     Key = "settings.ocr.hint"
	SettingsCapture                     Key = "settings.capture"
	SettingsSpeech                      Key = "settings.speech"
	SettingsSpeechService               Key = "settings.speech.service"
	SettingsSpeechHint                  Key = "settings.speech.hint"
	SettingsSpeechCustom                Key = "settings.speech.custom"
	SettingsSpeechScript                Key = "settings.speech.script"
	SettingsSpeechInvalid               Key = "settings.speech.invalid"
	SettingsSpeechVoice                 Key = "settings.speech.voice"
	SettingsSpeechModel                 Key = "settings.speech.model"
	SettingsSpeechVolc                  Key = "settings.speech.volc"
	SettingsSpeechSelect                Key = "settings.speech.select"
	SettingsSpeechSelectVoice           Key = "settings.speech.selectVoice"
	SettingsSpeechAppIDPlaceholder      Key = "settings.speech.appId.placeholder"
	SettingsSpeechTokenPlaceholder      Key = "settings.speech.token.placeholder"
	SettingsVoiceZH                     Key = "settings.voice.zh"
	SettingsVoiceEN                     Key = "settings.voice.en"
	SettingsRate                        Key = "settings.speech.rate"
	SettingsPitch                       Key = "settings.speech.pitch"
	SettingsVolume                      Key = "settings.speech.volume"
	SettingsCaptions                    Key = "settings.captions"
	CaptionRecognition                  Key = "settings.captions.recognition"
	CaptionApplication                  Key = "settings.captions.application"
	CaptionApplicationHint              Key = "settings.captions.applicationHint"
	CaptionAllApps                      Key = "settings.captions.allApps"
	CaptionAppUnavailable               Key = "settings.captions.appUnavailable"
	CaptionProvider                     Key = "settings.captions.provider"
	CaptionAppleSpeech                  Key = "settings.captions.appleSpeech"
	CaptionRealtime                     Key = "settings.captions.realtime"
	CaptionSourceLanguage               Key = "settings.captions.sourceLanguage"
	CaptionLanguages                    Key = "settings.captions.languages"
	CaptionSearchLanguage               Key = "settings.captions.searchLanguage"
	CaptionNoLanguage                   Key = "settings.captions.noLanguage"
	CaptionInstalled                    Key = "settings.captions.installed"
	CaptionDownload                     Key = "settings.captions.download"
	CaptionDownloading                  Key = "settings.captions.downloading"
	CaptionAssetFailed                  Key = "settings.captions.assetFailed"
	CaptionAssetLimit                   Key = "settings.captions.assetLimit"
	CaptionAssetHint                    Key = "settings.captions.assetHint"
	CaptionAssetRelease                 Key = "settings.captions.assetRelease"
	CaptionAssetReleased                Key = "settings.captions.assetReleased"
	CaptionAssetRefresh                 Key = "settings.captions.assetRefresh"
	CaptionAppleUnavailable             Key = "settings.captions.appleUnavailable"
	CaptionAppleHint                    Key = "settings.captions.appleHint"
	CaptionAudioHint                    Key = "settings.captions.audioHint"
	CaptionEndpoint                     Key = "settings.captions.endpoint"
	CaptionEndpointHint                 Key = "settings.captions.endpointHint"
	CaptionModel                        Key = "settings.captions.model"
	CaptionLanguage                     Key = "settings.captions.language"
	CaptionLanguageHint                 Key = "settings.captions.languageHint"
	CaptionKeyRequired                  Key = "settings.captions.keyRequired"
	CaptionInvalidASR                   Key = "settings.captions.invalidASR"
	CaptionPolish                       Key = "settings.captions.polish"
	CaptionPolishHint                   Key = "settings.captions.polishHint"
	CaptionPolishModel                  Key = "settings.captions.polishModel"
	CaptionDefaultModel                 Key = "settings.captions.defaultModel"
	CaptionPrompt                       Key = "settings.captions.prompt"
	CaptionPromptHint                   Key = "settings.captions.promptHint"
	CaptionMode                         Key = "settings.captions.mode"
	CaptionBoth                         Key = "settings.captions.both"
	CaptionOriginalOnly                 Key = "settings.captions.originalOnly"
	CaptionTranslationOnly              Key = "settings.captions.translationOnly"
	CaptionTranslator                   Key = "settings.captions.translator"
	CaptionFirstService                 Key = "settings.captions.firstService"
	CaptionApple                        Key = "settings.captions.apple"
	CaptionNoService                    Key = "settings.captions.noService"
	CaptionTarget                       Key = "settings.captions.target"
	CaptionTranslationHint              Key = "settings.captions.translationHint"
	CaptionTranslationOff               Key = "settings.captions.translationOff"
	CaptionPreview                      Key = "settings.captions.preview"
	CaptionSampleOriginal               Key = "settings.captions.sampleOriginal"
	CaptionSampleTranslation            Key = "settings.captions.sampleTranslation"
	CaptionBackground                   Key = "settings.captions.background"
	CaptionColorHint                    Key = "settings.captions.colorHint"
	CaptionReverse                      Key = "settings.captions.reverse"
	CaptionOutline                      Key = "settings.captions.outline"
	CaptionBold                         Key = "settings.captions.bold"
	CaptionResetStyle                   Key = "settings.captions.resetStyle"
	SettingsTemplateInvalid             Key = "settings.template.invalid"
	SettingsTemplates                   Key = "settings.templates"
	SettingsTemplateName                Key = "settings.template.name"
	SettingsTemplateGradient            Key = "settings.template.gradient"
	SettingsTemplateColors              Key = "settings.template.colors"
	SettingsTemplatePadding             Key = "settings.template.padding"
	SettingsTemplateRadius              Key = "settings.template.radius"
	SettingsTemplateBlur                Key = "settings.template.blur"
	SettingsTemplateOffset              Key = "settings.template.offset"
	SettingsTemplateShadow              Key = "settings.template.shadow"
	SettingsTemplateReset               Key = "settings.template.reset"
	SettingsPin                         Key = "settings.pin"
	SettingsOutput                      Key = "settings.output"

	// Error categories.
	ErrorSelectionCanceled   Key = "error.selectionCanceled"
	ErrorSelectionTimedOut   Key = "error.selectionTimedOut"
	ErrorSelectionFailed     Key = "error.selectionFailed"
	ErrorSelectionPermission Key = "error.selectionPermission"
	ErrorTranslateEmpty      Key = "error.translateEmpty"
	ErrorTranslateFailed     Key = "error.translateFailed"
)

var allKeys = []Key{
	OCRCode, OCRProse, OCRStats, OCREditTranslate,
	OCROriginal, OCRHideOriginal, OCRRetry, OCRSendTo, OCRPinImage,
	ApplyTile, RestoreTile, CollageScale, RemoveTile, EditCollage,
	LanguageSettings,
	Crop, EditFirst,
	AutoScroll, PauseScroll, AutoPaused, AutoUnavailable, RecordArea,
	InspectSeam, DropJoin, ResumeCapture, JoinRemoved, SeamHint,
	AdaptiveClipboard, AdaptiveClipboardHint,
	HideStamp, ShowStamp,
	Arrange, AlignImage, CanvasColor,
	RepeatArea, ManualTranslation, DelayFive, UnavailableKeys, ScrollAcross, ScrollRight, Spotlight, JoinGrid, Gap, BatchOCR, RecentImages, ScreenshotCard, ShowInFinder, ReviewScan,
	ScrollAmbiguous, RawHistory, RawHistoryHint, ImageBudget, ClearHistory, ExtraCapture, DelayCapture, QuickCapture, QuickSave, EditImage, AddShelf, Shelf, ShelfFull, ShelfHint, JoinDown, JoinAcross, Watermark, WatermarkHint, WatermarkPlaceholder, MoreGroupAnnotate, MoreGroupCapture,
	ReplaceSelection, ReplaceFailed,
	CopyTable, CopyTSV, OriginalLines, MergeLines,
	SystemDictionary, NoDefinition, MissingPack, TranslationOS, UnsupportedPair,
	TrayCapture, TrayScreenshotTranslate, TraySilentOCR, TrayGrabTranslate, TrayScreenshotAI,
	TrayPreferences, TrayPermissions, TrayResetPinClickThrough, TrayClosePins, TrayQuit,
	ToastOCRCopied, TrayStatusNoText, TrayStatusImageCopied, TrayStatusImageSaved, TrayStatusActionFailed,
	ToastImageUploaded, ToastUploadFailed, ToastUploadTimeout, ToastUploadOnly, ToastCopyUploadFailed, ToastCopyUploadTimeout, ActionUpload,
	SettingsUpload, SettingsUploadEnable, SettingsUploadDesc, SettingsUploadScript, SettingsUploadExample, SettingsUploadCheck, SettingsUploadHint,
	SettingsUploadChecked, SettingsUploadInvalid, SettingsUploadRunError, SettingsUploadRequestError,
	SettingsUploadProvider, SettingsUploadCustom, SettingsUploadEndpoint, SettingsUploadEndpointHint,
	SettingsUploadBucket, SettingsUploadBucketName, SettingsUploadPrefix, SettingsUploadPrefixHint, SettingsUploadOptional,
	SettingsUploadRegion, SettingsUploadRegionHint, SettingsUploadPath, SettingsUploadS3Invalid, SettingsUploadS3Required,
	ToolSelect, ToolRect, ToolEllipse, ToolArrow, ToolLine, ToolBrush, ToolText, ToolMosaic, ToolBlur, ToolErase, ToolBackdrop,
	ToolUndo, ToolRedo, ToolClear, ToolLabelWidth, ToolLabelFont, ToolTextPlaceholder,
	ActionOCR, ActionQR, NoQRCode, ActionTranslate, ActionAI, ActionPin, ActionSave, ActionCopy, ActionCancel, ActionRefresh,
	ToolHighlighter, ToolStep, ToolRotateLeft, ToolRotateRight, ToolColorCopied, ToolCopyColorHint, ToolColorFormatHint, ToolRefreshed,
	ToolScroll, ToolMore, ToolScrollCapturing, ToolScrollFinish, ToolScrollMiss, ToolScrollLimit, ToolScrollDone,
	TrayPinClipboard, TrayHidePins, TrayShowPins, TrayStatusClipboardEmpty,

	PinOCR, PinTranslate, PinAI, PinZoomIn, PinZoomOut, PinZoomReset, PinOpacityUp, PinOpacityDown, PinClickThrough,
	PinRotateCW, PinRotateCCW, PinFlipH, PinFlipV, PinThumbnail, PinClose,
	PinCompare, PinFit,
	PanelPin, PanelUnpin, PanelClose, PanelCopy, PanelCopied, PanelExplain, PanelSummarize, PanelPolish, PanelCode,
	PanelOriginal, PanelTranslation, PanelTargetAuto, PanelTargetChinese, PanelTargetEnglish,
	PanelTitleOCR, PanelTitleTranslate, PanelTitleAI, PanelTitleSelection, PanelTitlePermissions,
	PanelStreaming, PanelThinking, PanelTranslating, PanelRecognizing, PanelGenerating, PanelDone, PanelOCRFailed, PanelNoText, PanelCaptureFailed, PanelNoDisplay, PanelEncodeFailed,
	PanelModelFailed, PanelTranslateFailed, PanelNoSelection, PanelSaved, PanelNativeMissing,
	PanelPermissionGuide, PanelPermissionGranted, PanelPermissionDenied,
	PanelBarcodes, PanelOpenInBrowser, PanelSpeak, PanelStop, PanelSpeakFailed, PanelSpeechFallback,
	PanelContinuousOCR, PanelContinueOCR, PanelNoTextHint, PanelEngineFailed,
	PanelRetry, PanelSwitchService, PanelNoModels, PanelOpenTranslation, PanelSelectionHint, PanelUseScreenshot,
	TranslateAdd, TranslateRemove, TranslateAdded, TranslateAllAdded, TranslateMissing, TranslateDuplicates, TranslateCount, TranslateOne,

	SettingsTitle, SettingsGeneral, SettingsModel, SettingsShortcuts, SettingsPermissions,
	SettingsLanguage, SettingsLanguageAuto, SettingsLanguageZhCN, SettingsLanguageEnglish, SettingsPinOpacity,
	SettingsProvider, SettingsProviderOpenAI, SettingsProviderResponses, SettingsBaseURL, SettingsTextModel, SettingsVisionModel,
	SettingsTranslateTarget, SettingsTargetAuto, SettingsTargetZhCN, SettingsTargetZhTW, SettingsTargetEnglish,
	SettingsTargetJA, SettingsTargetKO, SettingsTargetFR, SettingsTargetDE, SettingsTargetES, SettingsTargetRU, SettingsTargetPT, SettingsTargetIT,
	SettingsTranslateModelPlaceholder,
	SettingsDetectModels, SettingsDetecting, SettingsDetectedCount, SettingsNoModels, SettingsDetectFailed,
	SettingsTestAI, SettingsTestSpeech, SettingsCheckModel, SettingsCheckModelHint, SettingsCheckListHint, SettingsSpeechSample, SettingsChecking,
	SettingsCheckOK, SettingsSpeechPlayed, SettingsCheckFailed, SettingsSpeechFailed, SettingsCheckAudio, SettingsCheckTimeout,
	SettingsModelVision, SettingsModelText, SettingsUseTextModel, SettingsUseVisionModel,
	SettingsSave, SettingsSaved, SettingsSaveFailed, SettingsCredentialsLocked, SettingsCredentialsImport, SettingsCredentialsRetained,
	SettingsShortcutCapture, SettingsShortcutScreenshotTranslate, SettingsShortcutSilentOCR,
	SettingsShortcutGrabTranslate, SettingsShortcutScreenshotAI,
	SettingsShortcutPinFromClipboard, SettingsShortcutTogglePins,
	SettingsShortcutCaptions, SettingsShortcutCaptionPause, SettingsShortcutCaptionLock, SettingsShortcutCaptionMode,
	SettingsShortcutInvalid, SettingsShortcutConflict, SettingsShortcutHint,
	SettingsPermissionScreenRecording, SettingsPermissionAccessibility, SettingsPermissionGranted,
	SettingsPermissionNotGranted, SettingsPermissionRefresh, SettingsPermissionRefreshing, SettingsPermissionOpenScreen,
	SettingsPermissionOpenAccessibility, SettingsPermissionFailed,
	SettingsPinFollowSpaces, SettingsActions, SettingsActionsBuiltin, SettingsActionsCustom,
	SettingsActionsBuiltinHint, SettingsActionAdd, SettingsActionName, SettingsActionPrompt,
	SettingsActionSupportsText, SettingsActionSupportsImage, SettingsActionShortcut,
	SettingsActionDelete, SettingsActionNamePlaceholder, SettingsActionPromptPlaceholder,
	SettingsActionShortcutPlaceholder, SettingsActionErrorName, SettingsActionErrorPrompt,
	SettingsActionErrorShortcutFormat, SettingsActionErrorShortcutConflict, SettingsActionErrorSave,
	SettingsLaunchAtLogin, SettingsTranslationEngines, SettingsTranslationEnginesHint, SettingsEngineAdd,
	SettingsEngineName, SettingsEngineType, SettingsEngineBaseURL, SettingsEngineModel, SettingsEngineEnabled,
	SettingsEngineDelete, SettingsEngineKey, SettingsEngineKeyConfigured, SettingsEngineKeyNotConfigured,
	SettingsEngineKeySet, SettingsEngineKeyClear, SettingsEngineKeyPlaceholder, SettingsEngineKeySaved,
	SettingsEngineKeyCleared, SettingsEngineKeyFailed, SettingsEngineNamePlaceholder, SettingsEngineErrorName,
	SettingsEngineErrorType, SettingsEngineErrorDuplicate, SettingsEngineTypeOpenAI, SettingsEngineTypeResponses,
	SettingsSearchPlaceholder, SettingsGroupBasics, SettingsGroupCapture, SettingsGroupTools, SettingsGroupOther,
	SettingsGeneralPin, SettingsPinOpacityDesc, SettingsPinFollowSpacesDesc, SettingsLaunchAtLoginDesc,
	SettingsLoginOpen, SettingsLoginApproval, SettingsLoginUnavailable, SettingsLoginNotFound, SettingsLoginLegacy, SettingsLoginFailed, SettingsLoginMigrationFailed,
	SettingsModelService, SettingsModelDefaults, SettingsModelDetectDesc,
	SettingsPermissionScreenDesc, SettingsPermissionAccessibilityDesc, SettingsPermissionOpen, SettingsPermissionGrant,
	SettingsBackup, BackupExport, BackupExportTitle, BackupExportHint, BackupExportButton, BackupModels,
	BackupSelectAll, BackupDeselectAll, BackupExclusions, BackupExcludedItems, BackupImport, BackupFile,
	BackupImportHint, BackupChoose, BackupConfirm, BackupConfirmDetail, BackupExported, BackupImported, BackupExportFailed, BackupImportFailed,
	SettingsAbout, SettingsAboutTagline, SettingsAboutLinks, SettingsAboutGitHub, SettingsAboutLicense, SettingsAboutVersion,
	SettingsProviders, SettingsProviderAdd, SettingsProviderDelete, SettingsProviderName, SettingsProviderNamePlaceholder,
	SettingsProviderModels, SettingsProviderModelAdd, SettingsProviderModelPlaceholder, SettingsProviderModelVision,
	SettingsProviderErrorName, SettingsProviderHint, SettingsProvidersEmpty, SettingsProvidersEmptyTitle,
	SettingsTranslate, SettingsTranslateEngine, SettingsTranslateEngineDesc, SettingsTranslateSystem, SettingsTranslateHint, SettingsTranslateHeroDesc,
	SettingsOCR, SettingsOCREngine, SettingsOCREngineDesc, SettingsOCRSystem, SettingsOCRHint, SettingsOCRHeroDesc,
	SettingsCapture, SettingsPin, SettingsOutput,
	SettingsSpeech, SettingsSpeechService, SettingsSpeechHint, SettingsSpeechCustom, SettingsSpeechScript, SettingsSpeechInvalid, SettingsSpeechVoice, SettingsSpeechModel, SettingsSpeechVolc, SettingsVoiceZH, SettingsVoiceEN, SettingsRate, SettingsPitch, SettingsVolume,
	SettingsSpeechSelect, SettingsSpeechSelectVoice, SettingsSpeechAppIDPlaceholder, SettingsSpeechTokenPlaceholder,
	SettingsCaptions, CaptionRecognition, CaptionApplication, CaptionApplicationHint, CaptionAllApps, CaptionAppUnavailable,
	CaptionProvider, CaptionAppleSpeech, CaptionRealtime, CaptionSourceLanguage, CaptionAppleUnavailable, CaptionAppleHint, CaptionAudioHint,
	CaptionLanguages, CaptionSearchLanguage, CaptionNoLanguage, CaptionInstalled, CaptionDownload, CaptionDownloading, CaptionAssetFailed, CaptionAssetLimit, CaptionAssetHint, CaptionAssetRelease, CaptionAssetReleased, CaptionAssetRefresh,
	CaptionEndpoint, CaptionEndpointHint, CaptionModel, CaptionLanguage, CaptionLanguageHint, CaptionKeyRequired, CaptionInvalidASR,
	CaptionPolish, CaptionPolishHint, CaptionPolishModel, CaptionDefaultModel, CaptionPrompt, CaptionPromptHint,
	CaptionMode, CaptionBoth, CaptionOriginalOnly, CaptionTranslationOnly, CaptionTranslator, CaptionFirstService, CaptionApple, CaptionNoService, CaptionTarget,
	CaptionTranslationHint, CaptionTranslationOff, CaptionPreview, CaptionSampleOriginal, CaptionSampleTranslation,
	CaptionBackground, CaptionColorHint, CaptionReverse, CaptionOutline, CaptionBold, CaptionResetStyle,
	SettingsTemplateInvalid, SettingsTemplates, SettingsTemplateName, SettingsTemplateGradient, SettingsTemplateColors,
	SettingsTemplatePadding, SettingsTemplateRadius, SettingsTemplateBlur, SettingsTemplateOffset, SettingsTemplateShadow, SettingsTemplateReset,
	SettingsActionsEmpty, SettingsShortcutsReset,
	SettingsAppearance, SettingsAppearanceSystem, SettingsAppearanceLight, SettingsAppearanceDark,
	SettingsModelsSelectPlaceholder, SettingsModelsSelectedCount, SettingsModelsSearchPlaceholder,
	ErrorSelectionCanceled, ErrorSelectionTimedOut, ErrorSelectionFailed, ErrorSelectionPermission, ErrorTranslateEmpty, ErrorTranslateFailed,
}

// AllKeys returns every defined UI dictionary key.
func AllKeys() []Key {
	return append([]Key(nil), allKeys...)
}

var dictionaries = map[Locale]map[Key]string{
	LocaleZhCN: {
		LanguageSettings: "打开语言与地区",
		Crop:             "裁剪",
		EditFirst:        "先编辑",
		HideStamp:        "本次隐藏水印",
		ShowStamp:        "恢复水印",
		AutoScroll:       "自动滚动", PauseScroll: "暂停滚动", AutoPaused: "自动滚动已暂停，可手动继续", AutoUnavailable: "请检查辅助功能权限及目标窗口", RecordArea: "录制选区（MP4 / GIF）",
		Arrange: "拼图预览", AlignImage: "对齐", CanvasColor: "底色",
		RepeatArea:              "重截上次选区",
		ManualTranslation:       "输入翻译",
		DelayFive:               "延时截图（5 秒）",
		UnavailableKeys:         "快捷键不可用：%s。请改键或重试。",
		ScrollAcross:            "横向长截图",
		ScrollRight:             "在选区内缓慢左右滚动",
		AdaptiveClipboard:       "适配访达与终端粘贴",
		AdaptiveClipboardHint:   "复制截图后，访达可粘贴文件，终端可粘贴路径。请求文件或路径时生成临时 PNG。",
		InspectSeam:             "检查接缝",
		DropJoin:                "撤销上次拼接",
		ResumeCapture:           "继续采集",
		JoinRemoved:             "已撤销。请滚回有重叠的位置后继续采集。",
		SeamHint:                "已暂停 · 橙色标记为接缝，正值保留更多内容",
		Spotlight:               "聚光灯",
		JoinGrid:                "网格拼图",
		Gap:                     "间距",
		BatchOCR:                "批量识别（本机）",
		RecentImages:            "最近的截图选区",
		ScreenshotCard:          "截图完成后显示快捷卡片",
		ShowInFinder:            "在访达中显示",
		ReviewScan:              "识别未完成，请手动核对整张图",
		ScrollAmbiguous:         "内容重复，已暂停。请回滚或改选区域",
		RawHistory:              "保留整屏原图历史",
		RawHistoryHint:          "仅存内存。关闭后清空原图，保留暂存架。",
		ImageBudget:             "原图历史和暂存架共享上限",
		ClearHistory:            "清空截图原图历史",
		ExtraCapture:            "更多截图方式",
		DelayCapture:            "延时截图 · %d 秒",
		QuickCapture:            "复制指针所在屏幕",
		QuickSave:               "另存指针所在屏幕…",
		EditImage:               "裁剪与标注",
		ApplyTile:               "应用到拼图",
		RemoveTile:              "移除这张",
		EditCollage:             "编辑整张拼图",
		RestoreTile:             "还原原图",
		CollageScale:            "输出缩放",
		AddShelf:                "加入暂存架",
		Shelf:                   "截图暂存架",
		ShelfFull:               "图片数量或大小超出上限",
		ShelfHint:               "在贴图右键菜单或截图工具栏添加成图。按勾选顺序拼接，退出后清空。",
		JoinDown:                "纵向拼接",
		JoinAcross:              "横向拼接",
		Watermark:               "文字水印",
		WatermarkHint:           "导出或复制时叠加在右下角，{date} 会自动替换为当天日期。",
		WatermarkPlaceholder:    "例如：Kairo {date}（留空不添加）",
		MoreGroupAnnotate:       "标注与修饰",
		MoreGroupCapture:        "画面与采集",
		TrayCapture:             "截图",
		TrayScreenshotTranslate: "截图翻译",
		TraySilentOCR:           "静默 OCR",

		TrayGrabTranslate:          "划词翻译",
		TrayScreenshotAI:           "截图 AI",
		TrayPreferences:            "偏好设置…",
		TrayPermissions:            "权限…",
		TrayResetPinClickThrough:   "恢复鼠标交互",
		TrayClosePins:              "关闭全部贴图",
		TrayPinClipboard:           "贴图",
		TrayHidePins:               "隐藏全部贴图",
		TrayShowPins:               "显示全部贴图",
		TrayQuit:                   "退出 Kairo",
		ToastOCRCopied:             "文字已复制到剪贴板",
		ToastImageUploaded:         "图片已复制并上传",
		ToastUploadFailed:          "图片已复制，上传失败",
		ToastUploadTimeout:         "图片已复制，上传结果未确认",
		ToastUploadOnly:            "图片已上传，复制失败",
		ToastCopyUploadFailed:      "复制和上传均失败",
		ToastCopyUploadTimeout:     "复制失败，上传结果未确认",
		ActionUpload:               "复制并上传",
		SettingsUpload:             "图片上传",
		SettingsUploadEnable:       "启用图片上传",
		SettingsUploadDesc:         "在截图工具栏显示「复制并上传」。普通复制不会上传图片。",
		SettingsUploadScript:       "上传脚本 · JavaScript",
		SettingsUploadExample:      "填入示例",
		SettingsUploadCheck:        "检查脚本",
		SettingsUploadHint:         "检查使用模拟数据，不会发送图片。上传地址、请求格式和成功条件由脚本决定。",
		SettingsUploadChecked:      "脚本检查通过 · %s",
		SettingsUploadInvalid:      "请检查图片上传脚本，需导出 upload(image) 函数。",
		SettingsUploadRunError:     "模拟执行失败。请检查脚本并返回 { ok: true } 或 { ok: false }。",
		SettingsUploadRequestError: "请用 http.request 发送一张图片，检查地址和请求格式。",
		SettingsUploadProvider:     "上传渠道",
		SettingsUploadCustom:       "自定义（moejs）",
		SettingsUploadEndpoint:     "接口地址",
		SettingsUploadEndpointHint: "AWS S3 留空；R2、B2、MinIO 请填 S3 API 地址。",
		SettingsUploadBucket:       "存储桶",
		SettingsUploadBucketName:   "存储桶名称",
		SettingsUploadPrefix:       "前缀",
		SettingsUploadPrefixHint:   "留空时，图片保存在存储桶根目录。",
		SettingsUploadOptional:     "可不填",
		SettingsUploadRegion:       "区域",
		SettingsUploadRegionHint:   "默认 us-east-1，R2 填 auto",
		SettingsUploadPath:         "路径预览　%s",
		SettingsUploadS3Invalid:    "请检查 S3 接口地址、存储桶、前缀和区域。远程地址须用 HTTPS。",
		SettingsUploadS3Required:   "请填写 S3 存储桶、Access Key 和 Secret。",
		TrayStatusNoText:           "未识别到文字",
		TrayStatusImageCopied:      "图片已复制到剪贴板",
		TrayStatusImageSaved:       "图片已保存",
		TrayStatusActionFailed:     "操作失败",
		TrayStatusClipboardEmpty:   "剪贴板没有可贴图的内容",

		ToolScroll:          "滚动长截图",
		ToolMore:            "更多工具",
		ToolScrollCapturing: "在选区内缓慢上下滚动",
		ToolScrollFinish:    "完成",
		ToolScrollMiss:      "未匹配，请回滚一点",
		ToolScrollLimit:     "已达拼接上限",
		ReplaceSelection:    "回填选区",
		ReplaceFailed:       "选区已变更或不可写，请复制译文",
		ToolScrollDone:      "长截图已生成",
		CopyTable:           "复制 Markdown 表格",
		CopyTSV:             "复制 TSV",
		OriginalLines:       "保留原行",
		OCRCode:             "代码重识",
		OCRProse:            "恢复常规识别",
		OCRStats:            "%d 行 · %d 字",
		OCROriginal:         "对照原图",
		OCRHideOriginal:     "收起原图",
		OCRRetry:            "换引擎重识",
		OCRSendTo:           "发送图片至 %s",
		OCRPinImage:         "贴出原图",
		OCREditTranslate:    "编辑后翻译",
		MergeLines:          "合并段落",
		SystemDictionary:    "系统词典（英语单词）",
		NoDefinition:        "本机词典未收录，可在翻译设置添加模型",
		MissingPack:         "请在系统设置 → 语言与地区 → 翻译语言中下载语言包",
		TranslationOS:       "需要 macOS 15 或更高版本",
		UnsupportedPair:     "不支持该语言组合，请调整目标语言",
		ToolSelect:          "选择 / 移动",
		ToolRect:            "矩形",
		ToolEllipse:         "椭圆",
		ToolArrow:           "箭头",
		ToolLine:            "直线",
		ToolBrush:           "画笔",
		ToolText:            "文本",
		ToolMosaic:          "马赛克",
		ToolBlur:            "模糊",
		ToolErase:           "智能抹除",
		ToolBackdrop:        "背景模板与缩放",
		ToolHighlighter:     "荧光笔",
		ToolStep:            "步骤序号",
		ToolRotateLeft:      "左旋",
		ToolRotateRight:     "右旋",
		ToolColorCopied:     "已复制色值 %s",
		ToolCopyColorHint:   "C 复制色值 · P 贴色卡",
		ToolColorFormatHint: "Shift 切换色值格式",
		ToolRefreshed:       "已刷新当前选区截图",
		ToolUndo:            "撤销",
		ToolRedo:            "重做",
		ToolClear:           "清空标注",
		ToolLabelWidth:      "线宽",
		ToolLabelFont:       "字号",
		ToolTextPlaceholder: "输入标注文字，回车确认",
		ActionOCR:           "OCR",
		ActionQR:            "二维码识别",
		NoQRCode:            "未识别到二维码或条形码",
		ActionTranslate:     "翻译",
		ActionAI:            "AI 识图",
		ActionPin:           "贴图",
		ActionSave:          "保存 PNG",
		ActionCopy:          "复制图片",
		ActionCancel:        "取消",
		ActionRefresh:       "刷新截图",

		PinOCR:          "OCR 提取",
		PinTranslate:    "翻译",
		PinAI:           "AI 解读",
		PinZoomIn:       "放大",
		PinZoomOut:      "缩小",
		PinZoomReset:    "重置缩放",
		PinCompare:      "半透明对照（O）",
		PinFit:          "适应屏幕（F）",
		PinOpacityUp:    "透明度 +10%",
		PinOpacityDown:  "透明度 -10%",
		PinClickThrough: "鼠标穿透",
		PinRotateCW:     "顺时针旋转 90°",
		PinRotateCCW:    "逆时针旋转 90°",
		PinFlipH:        "水平翻转",
		PinFlipV:        "垂直翻转",
		PinThumbnail:    "缩略图",
		PinClose:        "关闭",

		PanelPin:               "固定",
		PanelUnpin:             "取消固定",
		PanelClose:             "关闭",
		PanelCopy:              "复制",
		PanelCopied:            "已复制",
		PanelExplain:           "解释",
		PanelSummarize:         "总结",
		PanelPolish:            "润色",
		PanelCode:              "代码解读",
		PanelOriginal:          "原文",
		PanelTranslation:       "译文",
		PanelTargetAuto:        "自动",
		PanelTargetChinese:     "中文",
		PanelTargetEnglish:     "English",
		PanelTitleOCR:          "OCR 识别",
		PanelTitleTranslate:    "翻译",
		PanelTitleAI:           "AI 解读",
		PanelTitleSelection:    "划词文本",
		PanelTitlePermissions:  "权限状态",
		PanelStreaming:         "生成中…",
		PanelThinking:          "思考中…",
		PanelTranslating:       "翻译中…",
		PanelRecognizing:       "识别中…",
		PanelGenerating:        "生成中…",
		PanelDone:              "已完成",
		PanelOCRFailed:         "OCR 识别失败",
		PanelNoText:            "未识别到文字",
		PanelNoTextHint:        "试试放大文字，或重新框选更清晰的区域。",
		PanelCaptureFailed:     "截图失败，请在系统设置授予屏幕录制权限",
		PanelNoDisplay:         "没有可用显示器",
		PanelEncodeFailed:      "图片编码失败",
		PanelModelFailed:       "本地模型请求失败",
		PanelTranslateFailed:   "翻译失败",
		PanelNoSelection:       "未获取到选中文本",
		PanelSaved:             "已保存至 %s",
		PanelNativeMissing:     "原生桥接不可用，请运行 make native",
		PanelPermissionGuide:   "请在「系统设置 > 隐私与安全性」中授予缺失权限。",
		PanelPermissionGranted: "已授权",
		PanelPermissionDenied:  "未授权",
		PanelBarcodes:          "二维码",
		PanelOpenInBrowser:     "在浏览器打开",
		PanelSpeak:             "朗读",
		PanelStop:              "停止",
		PanelSpeakFailed:       "系统朗读失败",
		PanelSpeechFallback:    "在线朗读失败，已切换到 macOS 系统语音",
		PanelContinuousOCR:     "连续识别",
		PanelContinueOCR:       "继续框选",

		PanelEngineFailed:    "翻译失败",
		PanelRetry:           "重试",
		PanelSwitchService:   "切换翻译服务",
		PanelNoModels:        "没有适用于此文本的翻译服务。",
		PanelOpenTranslation: "打开翻译设置",
		PanelSelectionHint:   "请回到原应用，重新选中文字后按 %s。",
		PanelUseScreenshot:   "改用截图翻译",
		TranslateAdd:         "添加翻译服务",
		TranslateRemove:      "从翻译列表移除",
		TranslateAdded:       "已添加",
		TranslateAllAdded:    "所有服务均已添加，可在 AI 模型中配置更多模型",
		TranslateMissing:     "不可用",
		TranslateDuplicates:  "已合并重复的翻译模型，保留首次出现的设置。",
		TranslateCount:       "已启用 %d 个服务，默认使用首个可用服务。",
		TranslateOne:         "已启用 1 个服务。",

		SettingsTitle:                       "Kairo 偏好设置",
		SettingsGeneral:                     "通用",
		SettingsModel:                       "模型与翻译",
		SettingsShortcuts:                   "快捷键",
		SettingsPermissions:                 "权限",
		SettingsLanguage:                    "界面语言",
		SettingsLanguageAuto:                "跟随系统",
		SettingsLanguageZhCN:                "简体中文",
		SettingsLanguageEnglish:             "English",
		SettingsPinOpacity:                  "默认贴图透明度",
		SettingsProvider:                    "API 类型",
		SettingsProviderOpenAI:              "Chat Completions",
		SettingsProviderResponses:           "Responses",
		SettingsBaseURL:                     "服务地址",
		SettingsTextModel:                   "文本模型",
		SettingsVisionModel:                 "视觉模型",
		SettingsTranslateTarget:             "默认目标语言",
		SettingsTargetAuto:                  "自动（中英互译）",
		SettingsTargetZhCN:                  "简体中文",
		SettingsTargetZhTW:                  "繁體中文",
		SettingsTargetEnglish:               "English",
		SettingsTargetJA:                    "日本語",
		SettingsTargetKO:                    "한국어",
		SettingsTargetFR:                    "Français",
		SettingsTargetDE:                    "Deutsch",
		SettingsTargetES:                    "Español",
		SettingsTargetRU:                    "Русский",
		SettingsTargetPT:                    "Português",
		SettingsTargetIT:                    "Italiano",
		SettingsTranslateModelPlaceholder:   "请先在「AI 模型」中添加模型",
		SettingsDetectModels:                "获取可用模型",
		SettingsDetecting:                   "获取中…",
		SettingsDetectedCount:               "获取到 %d 个模型",
		SettingsNoModels:                    "未返回可用模型",
		SettingsDetectFailed:                "模型获取失败，请检查服务地址与 API Key",
		SettingsTestAI:                      "测试连接",
		SettingsTestSpeech:                  "测试朗读",
		SettingsCheckModel:                  "测试模型",
		SettingsCheckModelHint:              "发送一条简短消息，检查模型能否回复。",
		SettingsCheckListHint:               "未选择模型，仅测试能否获取模型列表。",
		SettingsSpeechSample:                "你好，这是 Kairo 的朗读测试。",
		SettingsChecking:                    "测试中…",
		SettingsCheckOK:                     "测试成功",
		SettingsSpeechPlayed:                "试听完成",
		SettingsCheckFailed:                 "测试失败，请检查服务地址、密钥和模型。",
		SettingsSpeechFailed:                "试听失败，请检查服务配置和音频输出。",
		SettingsCheckAudio:                  "音频格式不受支持或数据不完整。",
		SettingsCheckTimeout:                "请求超时，请稍后重试。",
		SettingsModelVision:                 "视觉",
		SettingsModelText:                   "文本",
		SettingsUseTextModel:                "设为文本模型",
		SettingsUseVisionModel:              "设为视觉模型",
		SettingsSave:                        "保存",
		SettingsSaved:                       "已保存并生效",
		SettingsSaveFailed:                  "保存失败",
		SettingsCredentialsLocked:           "无法读写密钥。请检查 config.json 与 .credentials.key 是否匹配、目录是否可写。",
		SettingsCredentialsImport:           "无法读取旧钥匙串条目。重启可重试，或重新填写密钥并保存。手动保存后将只使用本地配置，旧条目会保留。",
		SettingsCredentialsRetained:         "已切换到本地加密配置。旧钥匙串条目未能完全迁移或删除，请确认各服务可用后再手动清理。",
		SettingsShortcutCapture:             "区域截图",
		SettingsShortcutScreenshotTranslate: "截图翻译",
		SettingsShortcutSilentOCR:           "静默 OCR",
		SettingsShortcutGrabTranslate:       "划词翻译",

		SettingsShortcutScreenshotAI:        "截图 AI",
		SettingsShortcutPinFromClipboard:    "剪贴板贴图",
		SettingsShortcutTogglePins:          "显示/隐藏全部贴图",
		SettingsShortcutCaptions:            "开始或停止实时字幕",
		SettingsShortcutCaptionPause:        "暂停或继续实时字幕",
		SettingsShortcutCaptionLock:         "锁定或解锁字幕窗口",
		SettingsShortcutCaptionMode:         "切换字幕显示模式",
		SettingsShortcutInvalid:             "快捷键需包含 2–3 个按键（1–2 个修饰键 + 1 个主按键）",
		SettingsShortcutConflict:            "快捷键与其他功能冲突",
		SettingsShortcutHint:                "点击快捷键框并按下 2–3 个组合键录制（支持 ⌘ / ⌥ / ⌃ / ⇧），冲突时自动提示。",
		SettingsPermissionScreenRecording:   "屏幕录制",
		SettingsPermissionAccessibility:     "辅助功能",
		SettingsPermissionGranted:           "已授权",
		SettingsPermissionNotGranted:        "未授权",
		SettingsPermissionRefresh:           "刷新状态",
		SettingsPermissionRefreshing:        "刷新中…",
		SettingsPermissionOpenScreen:        "前往系统设置（屏幕录制）",
		SettingsPermissionOpenAccessibility: "前往系统设置（辅助功能）",
		SettingsPermissionFailed:            "权限查询失败",
		SettingsPinFollowSpaces:             "贴图跟随所有桌面空间（跨 Space）",
		SettingsActions:                     "动作",
		SettingsActionsBuiltin:              "内置动作",
		SettingsActionsCustom:               "自定义动作",
		SettingsActionsBuiltinHint:          "内置动作只读，可在结果浮窗与贴图右键菜单中使用",
		SettingsActionAdd:                   "新增动作",
		SettingsActionName:                  "动作名称",
		SettingsActionPrompt:                "System Prompt",
		SettingsActionSupportsText:          "支持文本",
		SettingsActionSupportsImage:         "支持图片",
		SettingsActionShortcut:              "快捷键（可选）",
		SettingsActionDelete:                "删除动作",
		SettingsActionNamePlaceholder:       "例如：翻译成俚语",
		SettingsActionPromptPlaceholder:     "描述该动作应如何处理输入",
		SettingsActionShortcutPlaceholder:   "录制快捷键",
		SettingsActionErrorName:             "AI 动作名称不能为空",
		SettingsActionErrorPrompt:           "AI 动作 Prompt 不能为空",
		SettingsActionErrorShortcutFormat:   "AI 动作快捷键格式无效",
		SettingsActionErrorShortcutConflict: "AI 动作快捷键冲突",
		SettingsActionErrorSave:             "AI 动作保存失败",
		SettingsLaunchAtLogin:               "登录时自动启动",
		SettingsTranslationEngines:          "翻译引擎",
		SettingsTranslationEnginesHint:      "可在翻译弹窗中切换已启用的服务。",
		SettingsEngineAdd:                   "新增翻译引擎",
		SettingsEngineName:                  "引擎名称",
		SettingsEngineType:                  "引擎类型",
		SettingsEngineBaseURL:               "服务地址",
		SettingsEngineModel:                 "模型",
		SettingsEngineEnabled:               "启用",
		SettingsEngineDelete:                "删除引擎",
		SettingsEngineKey:                   "API Key",
		SettingsEngineKeyConfigured:         "已配置（••••••••）",
		SettingsEngineKeyNotConfigured:      "未配置",
		SettingsEngineKeySet:                "保存",
		SettingsEngineKeyClear:              "清除",
		SettingsEngineKeyPlaceholder:        "输入 API Key",
		SettingsEngineKeySaved:              "API Key 已保存",
		SettingsEngineKeyCleared:            "API Key 已清除",
		SettingsEngineKeyFailed:             "API Key 保存失败",
		SettingsEngineNamePlaceholder:       "例如：OpenAI 官方",
		SettingsEngineErrorName:             "翻译引擎名称不能为空",
		SettingsEngineErrorType:             "翻译引擎类型无效",
		SettingsEngineErrorDuplicate:        "翻译引擎 ID 重复",
		SettingsEngineTypeOpenAI:            "OpenAI",
		SettingsEngineTypeResponses:         "Responses",
		SettingsSearchPlaceholder:           "搜索",
		SettingsGroupBasics:                 "基础设置",
		SettingsGroupCapture:                "截图与输出",
		SettingsGroupTools:                  "智能工具",
		SettingsGroupOther:                  "其他",
		SettingsGeneralPin:                  "贴图",
		SettingsPinOpacityDesc:              "新创建贴图窗口的默认不透明度。",
		SettingsPinFollowSpacesDesc:         "切换全屏或桌面空间时保持贴图可见。",
		SettingsLaunchAtLoginDesc:           "登录 macOS 时自动在后台启动 Kairo。",
		SettingsLoginOpen:                   "打开登录项…",
		SettingsLoginApproval:               "请在系统设置的「登录项」中允许 Kairo 自动启动。",
		SettingsLoginUnavailable:            "无法读取登录项，请从「应用程序」打开 Kairo。",
		SettingsLoginNotFound:               "未找到登录项，开启并保存后将尝试注册 Kairo。",
		SettingsLoginLegacy:                 "旧登录项仍在生效。请从「应用程序」重新打开 Kairo 以重试迁移。",
		SettingsLoginFailed:                 "无法更新登录项，请从「应用程序」打开 Kairo 后重试。",
		SettingsLoginMigrationFailed:        "旧登录项迁移失败。请将 Kairo 移至「应用程序」后重新打开，并检查系统设置中的登录项。",
		SettingsModelService:                "提供商与连接",
		SettingsModelDefaults:               "默认模型与目标语言",
		SettingsModelDetectDesc:             "从服务端点 /v1/models 拉取可用模型列表。",
		SettingsPermissionScreenDesc:        "截图、贴图和 OCR 需要录制屏幕。实时字幕需要录制系统音频。",
		SettingsPermissionAccessibilityDesc: "允许全局快捷键响应、划词获取与窗口辅助操作。",
		SettingsPermissionOpen:              "打开…",
		SettingsPermissionGrant:             "授予访问权限…",
		SettingsBackup:                      "备份",
		BackupExport:                        "导出",
		BackupExportTitle:                   "导出备份",
		BackupExportHint:                    "将勾选项的已保存设置合并为一个 .kairo 文件。",
		BackupExportButton:                  "导出…",
		BackupModels:                        "模型、翻译与 OCR",
		BackupSelectAll:                     "全选",
		BackupDeselectAll:                   "取消全选",
		BackupExclusions:                    "不包含",
		BackupExcludedItems:                 "API 密钥、自定义朗读脚本、图片上传配置、系统权限和截图内容",
		BackupImport:                        "导入",
		BackupFile:                          "备份文件",
		BackupImportHint:                    "选择 .kairo 文件，确认导入范围后点击「保存」生效。",
		BackupChoose:                        "选取…",
		BackupConfirm:                       "将这些设置导入偏好设置？",
		BackupConfirmDetail:                 "以下分组将替换当前编辑的内容，其他分组保持不变。请在保存前检查服务地址和快捷键。仅相同服务地址可沿用本机密钥。",
		BackupExported:                      "已导出备份",
		BackupImported:                      "已载入备份，请检查后点击「保存」。",
		BackupExportFailed:                  "导出失败，请检查保存位置。",
		BackupImportFailed:                  "无法导入，请检查备份文件、版本和快捷键冲突。",
		SettingsAbout:                       "关于",
		SettingsAboutTagline:                "为效率而生的原生 macOS 截图、贴图、OCR 与本地 AI 工具。",
		SettingsAboutLinks:                  "链接",
		SettingsAboutGitHub:                 "GitHub",
		SettingsAboutLicense:                "开源协议",
		SettingsAboutVersion:                "版本 %s",
		SettingsProviders:                   "AI 模型",
		SettingsProviderAdd:                 "新增提供商",
		SettingsProviderDelete:              "删除提供商",
		SettingsProviderName:                "提供商名称",
		SettingsProviderNamePlaceholder:     "例如：OpenAI / DeepSeek",
		SettingsProviderModels:              "模型列表",
		SettingsProviderModelAdd:            "添加模型",
		SettingsProviderModelPlaceholder:    "输入模型 ID，如 gpt-4o-mini",
		SettingsProviderModelVision:         "支持视觉",
		SettingsProviderErrorName:           "提供商名称不能为空",
		SettingsProviderHint:                "添加的提供商与模型可供翻译、OCR 及动作统一选择。",
		SettingsProvidersEmpty:              "添加 OpenAI 或 Responses 端点与模型，供翻译、OCR 及动作使用。",
		SettingsProvidersEmptyTitle:         "尚未配置 AI 提供商",
		SettingsTranslate:                   "翻译",
		SettingsTranslateHeroDesc:           "翻译选中的文字或截图中的内容。",
		SettingsTranslateEngine:             "翻译服务",
		SettingsTranslateEngineDesc:         "选择用于翻译的 AI 模型。",
		SettingsTranslateSystem:             "离线翻译",
		SettingsTranslateHint:               "Apple 离线翻译需要 macOS 15+ 和已下载的语言包。每次只使用一个服务，可在翻译弹窗中切换。",
		SettingsOCR:                         "文字识别",
		SettingsOCRHeroDesc:                 "提取截图和贴图中的文字。Apple Vision 还支持条码、表格和代码重识。",
		SettingsOCREngine:                   "识别引擎",
		SettingsOCREngineDesc:               "默认本机识别。选择视觉模型会将图片发送至所选服务。",
		SettingsOCRSystem:                   "Apple Vision（系统离线）",
		SettingsOCRHint:                     "静默复制、批量识别和隐私遮盖始终使用本机 Vision。",
		SettingsCapture:                     "截屏",
		SettingsSpeech:                      "语音朗读",
		SettingsCaptions:                    "实时字幕",
		CaptionRecognition:                  "音频来源与语音识别",
		CaptionApplication:                  "音频来源",
		CaptionApplicationHint:              "直接采集 Mac 播放的声音。可选择所有应用的声音（不含 Kairo），或仅选择一个正在运行的应用。",
		CaptionAllApps:                      "系统音频（所有应用）",
		CaptionAppUnavailable:               "所选应用不可用，请启动应用或重新选择",
		CaptionProvider:                     "识别服务",
		CaptionAppleSpeech:                  "Apple Speech（本机）",
		CaptionRealtime:                     "OpenAI Realtime / 兼容服务",
		CaptionSourceLanguage:               "源语言",
		CaptionLanguages:                    "下载语言",
		CaptionSearchLanguage:               "搜索语言或地区，如日语、ja-JP",
		CaptionNoLanguage:                   "没有匹配的语言",
		CaptionInstalled:                    "已安装",
		CaptionDownload:                     "下载并使用",
		CaptionDownloading:                  "正在下载",
		CaptionAssetFailed:                  "操作失败，请检查网络和可用空间后重试。",
		CaptionAssetLimit:                   "已达系统保留上限，请先取消保留其他语言。",
		CaptionAssetHint:                    "从 Apple 下载语音模型，完成后切换源语言。取消保留可腾出名额，模型由系统管理。",
		CaptionAssetRelease:                 "取消保留",
		CaptionAssetReleased:                "已取消保留",
		CaptionAssetRefresh:                 "刷新语言列表",
		CaptionAppleUnavailable:             "本机暂时无法识别所选语言。请选择本机可用的语言，或手动切换识别服务。",
		CaptionAppleHint:                    "音频只在本机处理。需要系统录音权限，旧版 macOS 还需语音识别权限。启用在线润色或翻译时，相应服务会收到字幕文本。",
		CaptionAudioHint:                    "从菜单栏启动字幕并确认后，Kairo 会将所选系统音频发送至识别服务。需要系统录音权限。",
		CaptionEndpoint:                     "WebSocket 地址",
		CaptionEndpointHint:                 "填写兼容 OpenAI Realtime 的完整 wss:// 地址。更改地址会清除 API Key。",
		CaptionModel:                        "识别模型",
		CaptionLanguage:                     "语音语言",
		CaptionLanguageHint:                 "留空自动检测，或输入 ISO 639-1 代码，如 zh、en",
		CaptionKeyRequired:                  "使用 OpenAI 识别语音前，请先填写 API Key。",
		CaptionInvalidASR:                   "请检查 WebSocket 地址、API Key、识别模型和两位语言代码。",
		CaptionPolish:                       "AI 润色",
		CaptionPolishHint:                   "将转写文本发送给所选 AI 模型，修正识别错误和标点。仅显示原文时也可使用。",
		CaptionPolishModel:                  "润色模型",
		CaptionDefaultModel:                 "默认文本模型",
		CaptionPrompt:                       "补充提示词",
		CaptionPromptHint:                   "可选，例如：保留产品名称的英文拼写。",
		CaptionMode:                         "字幕模式",
		CaptionBoth:                         "原文和译文",
		CaptionOriginalOnly:                 "仅原文（关闭翻译）",
		CaptionTranslationOnly:              "仅译文",
		CaptionTranslator:                   "翻译服务",
		CaptionFirstService:                 "首个可用服务",
		CaptionApple:                        "Apple 离线翻译",
		CaptionNoService:                    "请先启用翻译服务",
		CaptionTarget:                       "目标语言",
		CaptionTranslationHint:              "在线翻译会收到短语和整句，必要时还会参考相邻一句，可能增加费用。Apple 离线翻译只在本机处理，需先下载语言包。",
		CaptionTranslationOff:               "仅显示原文时，不会向翻译服务发送文本。",
		CaptionPreview:                      "字幕样式 · 本地示例",
		CaptionSampleOriginal:               "Welcome back!",
		CaptionSampleTranslation:            "欢迎回来！",
		CaptionBackground:                   "背景与不透明度",
		CaptionColorHint:                    "请按 #RRGGBB 格式输入颜色，例如 #FFEBAD。",
		CaptionReverse:                      "译文在上",
		CaptionOutline:                      "文字描边",
		CaptionBold:                         "粗体",
		CaptionResetStyle:                   "重置字幕样式",
		SettingsSpeechService:               "朗读服务",
		SettingsSpeechHint:                  "在线服务会收到朗读文本。合成失败时自动切换到 macOS 系统语音。API 密钥加密保存在本地配置中。",
		SettingsSpeechCustom:                "自定义（moejs）",
		SettingsSpeechScript:                "导出 buildRequest(task)，返回 headers、body 和 audioPath。留空路径表示直接返回音频。",
		SettingsSpeechInvalid:               "请检查朗读服务地址、模型、音色、应用 ID 或自定义脚本。",
		SettingsSpeechVoice:                 "音色",
		SettingsSpeechModel:                 "语音模型",
		SettingsSpeechVolc:                  "火山引擎",
		SettingsSpeechSelect:                "选择朗读服务",
		SettingsSpeechSelectVoice:           "选择音色",
		SettingsSpeechAppIDPlaceholder:      "输入火山引擎应用的 App ID",
		SettingsSpeechTokenPlaceholder:      "输入火山引擎 Access Token",
		SettingsVoiceZH:                     "中文音色",
		SettingsVoiceEN:                     "英文音色",
		SettingsRate:                        "语速",
		SettingsPitch:                       "音调调整",
		SettingsVolume:                      "音量调整",
		SettingsTemplateInvalid:             "请检查截屏模板的名称和颜色（#RRGGBB）。",
		SettingsTemplates:                   "背景模板",
		SettingsTemplateName:                "模板名称",
		SettingsTemplateGradient:            "渐变背景",
		SettingsTemplateColors:              "背景颜色",
		SettingsTemplatePadding:             "边距",
		SettingsTemplateRadius:              "圆角",
		SettingsTemplateBlur:                "阴影模糊（0 为关闭）",
		SettingsTemplateOffset:              "阴影偏移",
		SettingsTemplateShadow:              "阴影颜色",
		SettingsTemplateReset:               "重置当前模板",
		SettingsPin:                         "贴图",
		SettingsOutput:                      "输出",
		SettingsActionsEmpty:                "暂未创建自定义动作，可添加常用提示词一键处理文本或截图。",
		SettingsShortcutsReset:              "恢复默认",
		SettingsAppearance:                  "外观",
		SettingsAppearanceSystem:            "系统",
		SettingsAppearanceLight:             "浅色",
		SettingsAppearanceDark:              "深色",
		SettingsModelsSelectPlaceholder:     "选择模型",
		SettingsModelsSelectedCount:         "已选 %d 个模型",
		SettingsModelsSearchPlaceholder:     "搜索模型…",

		ErrorSelectionCanceled:   "已取消选取",
		ErrorSelectionTimedOut:   "读取选中文本超时",
		ErrorSelectionFailed:     "选取失败",
		ErrorSelectionPermission: "需要辅助功能权限才能划词翻译，请在系统设置 → 隐私与安全性 → 辅助功能中开启 Kairo",
		ErrorTranslateEmpty:      "没有可翻译的文本",
		ErrorTranslateFailed:     "翻译失败",
	},
	LocaleEN: {
		LanguageSettings: "Open Language & Region",
		Crop:             "Crop",
		EditFirst:        "Edit first",
		HideStamp:        "Hide Watermark This Time",
		ShowStamp:        "Restore Watermark",
		AutoScroll:       "Auto-scroll", PauseScroll: "Pause", AutoPaused: "Paused. Scroll manually to continue.", AutoUnavailable: "Check Accessibility and target window", RecordArea: "Record Area (MP4 / GIF)",
		Arrange: "Collage Preview", AlignImage: "Align", CanvasColor: "Fill",
		RepeatArea:              "Recapture Last Area",
		ManualTranslation:       "Type to Translate",
		DelayFive:               "Capture in 5 Seconds",
		UnavailableKeys:         "Unavailable shortcuts: %s. Reassign or retry.",
		ScrollAcross:            "Horizontal Scrolling Capture",
		ScrollRight:             "Scroll slowly left or right",
		AdaptiveClipboard:       "Adapt Paste for Finder and terminals",
		AdaptiveClipboardHint:   "Paste a copied screenshot as a file in Finder or a path in a terminal. A temporary PNG is created on request.",
		InspectSeam:             "Seam",
		DropJoin:                "Undo Last Join",
		ResumeCapture:           "Resume",
		JoinRemoved:             "Join removed. Scroll back to overlapping content before resuming.",
		SeamHint:                "Paused · Orange marks the seam. Positive offsets keep more content.",
		Spotlight:               "Spotlight",
		JoinGrid:                "Grid",
		Gap:                     "Gap",
		BatchOCR:                "Batch OCR (on device)",
		RecentImages:            "Recent Capture Areas",
		ScreenshotCard:          "Show a quick action card after capture",
		ShowInFinder:            "Show in Finder",
		ReviewScan:              "Incomplete scan. Review the entire image manually.",
		ScrollAmbiguous:         "Repeated rows. Scroll back or reselect",
		RawHistory:              "Keep full-screen history",
		RawHistoryHint:          "Memory only. Turning off clears originals, not the shelf.",
		ImageBudget:             "Shared history and shelf limit",
		ClearHistory:            "Clear Original Screenshots",
		ExtraCapture:            "More Capture Options",
		DelayCapture:            "Capture in %d s",
		QuickCapture:            "Copy Screen Under Pointer",
		QuickSave:               "Save Screen Under Pointer…",
		EditImage:               "Crop & Annotate",
		ApplyTile:               "Apply to Collage",
		RemoveTile:              "Remove Image",
		EditCollage:             "Edit Whole Collage",
		RestoreTile:             "Restore Original",
		CollageScale:            "Output scale",
		AddShelf:                "Add to Shelf",
		Shelf:                   "Screenshot Shelf",
		ShelfFull:               "Too many images or image size limit exceeded",
		ShelfHint:               "Add finished images from a pin or the capture toolbar. Join in selection order. Cleared on quit.",
		JoinDown:                "Join vertically",
		JoinAcross:              "Join horizontally",
		Watermark:               "Text Watermark",
		WatermarkHint:           "Added to the bottom-right on export or copy. {date} inserts today's date.",
		WatermarkPlaceholder:    "e.g. Kairo {date} (empty to disable)",
		MoreGroupAnnotate:       "Annotate",
		MoreGroupCapture:        "Frame & Capture",
		TrayCapture:             "Capture",
		TrayScreenshotTranslate: "Screenshot Translate",
		TraySilentOCR:           "Silent OCR",

		TrayGrabTranslate:          "Translate Selection",
		TrayScreenshotAI:           "Screenshot AI",
		TrayPreferences:            "Preferences…",
		TrayPermissions:            "Permissions…",
		TrayResetPinClickThrough:   "Restore Mouse Interaction",
		TrayClosePins:              "Close All Pins",
		TrayPinClipboard:           "Pin",
		TrayHidePins:               "Hide All Pins",
		TrayShowPins:               "Show All Pins",
		TrayQuit:                   "Quit Kairo",
		ToastOCRCopied:             "Text copied to clipboard",
		ToastImageUploaded:         "Image copied and uploaded",
		ToastUploadFailed:          "Image copied, upload failed",
		ToastUploadTimeout:         "Image copied, upload unconfirmed",
		ToastUploadOnly:            "Image uploaded, copy failed",
		ToastCopyUploadFailed:      "Copy and upload failed",
		ToastCopyUploadTimeout:     "Copy failed, upload unconfirmed",
		ActionUpload:               "Copy and Upload",
		SettingsUpload:             "Image Upload",
		SettingsUploadEnable:       "Enable image upload",
		SettingsUploadDesc:         "Show Copy and Upload in the capture toolbar. Copy alone never uploads.",
		SettingsUploadScript:       "Upload Script · JavaScript",
		SettingsUploadExample:      "Insert Example",
		SettingsUploadCheck:        "Check Script",
		SettingsUploadHint:         "Checks use mock data and send nothing. Your script defines the destination, request format, and success criteria.",
		SettingsUploadChecked:      "Script check passed · %s",
		SettingsUploadInvalid:      "Check the image upload script. It must export an upload(image) function.",
		SettingsUploadRunError:     "Simulation failed. Check the script and return { ok: true } or { ok: false }.",
		SettingsUploadRequestError: "Send one image with http.request. Check the address and request format.",
		SettingsUploadProvider:     "Upload Provider",
		SettingsUploadCustom:       "Custom (moejs)",
		SettingsUploadEndpoint:     "Endpoint",
		SettingsUploadEndpointHint: "Leave blank for AWS S3. For R2, B2 or MinIO, enter the S3 API endpoint.",
		SettingsUploadBucket:       "Bucket",
		SettingsUploadBucketName:   "Bucket name",
		SettingsUploadPrefix:       "Prefix",
		SettingsUploadPrefixHint:   "Leave blank to store images at the root of the bucket.",
		SettingsUploadOptional:     "Optional",
		SettingsUploadRegion:       "Region",
		SettingsUploadRegionHint:   "Defaults to us-east-1; use auto for R2",
		SettingsUploadPath:         "Path preview: %s",
		SettingsUploadS3Invalid:    "Check the S3 endpoint, bucket, prefix and region. Remote endpoints require HTTPS.",
		SettingsUploadS3Required:   "Enter the S3 bucket, Access Key and Secret.",
		TrayStatusNoText:           "No text recognized",
		TrayStatusImageCopied:      "Image copied to clipboard",
		TrayStatusImageSaved:       "Image saved",
		TrayStatusActionFailed:     "Action failed",
		TrayStatusClipboardEmpty:   "Clipboard has no image or text to pin",

		ToolScroll:          "Scrolling Capture",
		ToolMore:            "More Tools",
		ToolScrollCapturing: "Scroll slowly up or down",
		ToolScrollFinish:    "Finish",
		ToolScrollMiss:      "No match. Scroll back a little",
		ToolScrollLimit:     "Stitching limit reached",
		ReplaceSelection:    "Replace selection",
		ReplaceFailed:       "Selection changed or is read-only. Copy the translation instead.",
		ToolScrollDone:      "Long screenshot created",
		CopyTable:           "Copy Markdown table",
		CopyTSV:             "Copy TSV",
		OriginalLines:       "Keep lines",
		OCRCode:             "Read as Code",
		OCRProse:            "Restore Text",
		OCRStats:            "%d lines · %d chars",
		OCROriginal:         "View Image",
		OCRHideOriginal:     "Hide Image",
		OCRRetry:            "Rerun OCR",
		OCRSendTo:           "Send image to %s",
		OCRPinImage:         "Pin Image",
		OCREditTranslate:    "Edit & Translate",
		MergeLines:          "Merge lines",
		SystemDictionary:    "Dictionary (English words)",
		NoDefinition:        "No local definition. Add a model in Translation settings.",
		MissingPack:         "Download languages in System Settings → Language & Region → Translation Languages",
		TranslationOS:       "Requires macOS 15 or later",
		UnsupportedPair:     "Unsupported language pair. Change the target language.",
		ToolSelect:          "Select / Move",
		ToolRect:            "Rect",
		ToolEllipse:         "Ellipse",
		ToolArrow:           "Arrow",
		ToolLine:            "Line",
		ToolBrush:           "Brush",
		ToolText:            "Text",
		ToolMosaic:          "Mosaic",
		ToolBlur:            "Blur",
		ToolErase:           "Smart Erase",
		ToolBackdrop:        "Background Templates & Resize",
		ToolHighlighter:     "Highlighter",
		ToolStep:            "Step Marker",
		ToolRotateLeft:      "Rotate Left",
		ToolRotateRight:     "Rotate Right",
		ToolColorCopied:     "Color copied %s",
		ToolCopyColorHint:   "C copy · P pin color",
		ToolColorFormatHint: "Shift to cycle formats",
		ToolRefreshed:       "Current selection refreshed",
		ToolUndo:            "Undo",
		ToolRedo:            "Redo",
		ToolClear:           "Clear annotations",
		ToolLabelWidth:      "Width",
		ToolLabelFont:       "Font",
		ToolTextPlaceholder: "Type text, press Enter",
		ActionOCR:           "OCR",
		ActionQR:            "Scan QR Code",
		NoQRCode:            "No QR code or barcode found",
		ActionTranslate:     "Translate",
		ActionAI:            "AI Vision",
		ActionPin:           "Pin",
		ActionSave:          "Save PNG",
		ActionCopy:          "Copy Image",
		ActionCancel:        "Cancel",
		ActionRefresh:       "Refresh Shot",

		PinOCR:          "OCR Extract",
		PinTranslate:    "Translate",
		PinAI:           "AI Analyze",
		PinZoomIn:       "Zoom In",
		PinZoomOut:      "Zoom Out",
		PinZoomReset:    "Reset Zoom",
		PinCompare:      "Compare at 55% (O)",
		PinFit:          "Fit to Screen (F)",
		PinOpacityUp:    "Opacity +10%",
		PinOpacityDown:  "Opacity -10%",
		PinClickThrough: "Click-through",
		PinRotateCW:     "Rotate 90° Clockwise",
		PinRotateCCW:    "Rotate 90° Counter-clockwise",
		PinFlipH:        "Flip Horizontally",
		PinFlipV:        "Flip Vertically",
		PinThumbnail:    "Thumbnail",
		PinClose:        "Close",

		PanelPin:               "Pin",
		PanelUnpin:             "Unpin",
		PanelClose:             "Close",
		PanelCopy:              "Copy",
		PanelCopied:            "Copied",
		PanelExplain:           "Explain",
		PanelSummarize:         "Summarize",
		PanelPolish:            "Polish",
		PanelCode:              "Code",
		PanelOriginal:          "Original",
		PanelTranslation:       "Translation",
		PanelTargetAuto:        "Auto",
		PanelTargetChinese:     "Chinese",
		PanelTargetEnglish:     "English",
		PanelTitleOCR:          "OCR",
		PanelTitleTranslate:    "Translate",
		PanelTitleAI:           "AI",
		PanelTitleSelection:    "Selection",
		PanelTitlePermissions:  "Permissions",
		PanelStreaming:         "Generating…",
		PanelThinking:          "Thinking…",
		PanelTranslating:       "Translating…",
		PanelRecognizing:       "Recognizing…",
		PanelGenerating:        "Generating…",
		PanelDone:              "Done",
		PanelOCRFailed:         "OCR failed",
		PanelNoText:            "No text recognized",
		PanelNoTextHint:        "Try zooming in or selecting a clearer area.",
		PanelCaptureFailed:     "Capture failed. Grant Screen Recording permission in System Settings.",
		PanelNoDisplay:         "No display is available.",
		PanelEncodeFailed:      "Unable to encode image.",
		PanelModelFailed:       "Local model request failed.",
		PanelTranslateFailed:   "Translation failed",
		PanelNoSelection:       "No selected text",
		PanelSaved:             "Saved to %s",
		PanelNativeMissing:     "Native bridge unavailable. Run make native.",
		PanelPermissionGuide:   "Open System Settings > Privacy & Security to grant missing permissions.",
		PanelPermissionGranted: "Granted",
		PanelPermissionDenied:  "Not granted",
		PanelBarcodes:          "QR Codes",
		PanelOpenInBrowser:     "Open in Browser",
		PanelSpeak:             "Speak",
		PanelStop:              "Stop",
		PanelSpeakFailed:       "Speech synthesis failed",
		PanelSpeechFallback:    "Online speech failed. Using macOS speech.",
		PanelContinuousOCR:     "Continuous OCR",
		PanelContinueOCR:       "Select next area",

		PanelEngineFailed:    "Translation failed",
		PanelRetry:           "Retry",
		PanelSwitchService:   "Switch translation service",
		PanelNoModels:        "No enabled service can translate this text.",
		PanelOpenTranslation: "Open Translation Settings",
		PanelSelectionHint:   "Return to the original app, select the text again, then press %s.",
		PanelUseScreenshot:   "Translate a Screenshot",
		TranslateAdd:         "Add translation service",
		TranslateRemove:      "Remove from translation list",
		TranslateAdded:       "Added",
		TranslateAllAdded:    "All services added. Configure more in AI Models.",
		TranslateMissing:     "Unavailable",
		TranslateDuplicates:  "Duplicate translation models merged. The first entry was kept.",
		TranslateCount:       "%d services enabled. The first available service is used by default.",
		TranslateOne:         "1 service enabled.",

		SettingsTitle:                       "Kairo Preferences",
		SettingsGeneral:                     "General",
		SettingsModel:                       "Model & Translate",
		SettingsShortcuts:                   "Shortcuts",
		SettingsPermissions:                 "Permissions",
		SettingsLanguage:                    "Interface Language",
		SettingsLanguageAuto:                "Follow System",
		SettingsLanguageZhCN:                "简体中文",
		SettingsLanguageEnglish:             "English",
		SettingsPinOpacity:                  "Default Pin Opacity",
		SettingsProvider:                    "API Type",
		SettingsProviderOpenAI:              "Chat Completions",
		SettingsProviderResponses:           "Responses",
		SettingsBaseURL:                     "Service URL",
		SettingsTextModel:                   "Text Model",
		SettingsVisionModel:                 "Vision Model",
		SettingsTranslateTarget:             "Default Target Language",
		SettingsTargetAuto:                  "Auto (zh ↔ en)",
		SettingsTargetZhCN:                  "简体中文",
		SettingsTargetZhTW:                  "繁體中文",
		SettingsTargetEnglish:               "English",
		SettingsTargetJA:                    "日本語",
		SettingsTargetKO:                    "한국어",
		SettingsTargetFR:                    "Français",
		SettingsTargetDE:                    "Deutsch",
		SettingsTargetES:                    "Español",
		SettingsTargetRU:                    "Русский",
		SettingsTargetPT:                    "Português",
		SettingsTargetIT:                    "Italiano",
		SettingsTranslateModelPlaceholder:   "Add a model in AI Models first",
		SettingsDetectModels:                "Fetch Models",
		SettingsDetecting:                   "Fetching…",
		SettingsDetectedCount:               "Fetched %d models",
		SettingsNoModels:                    "No models returned",
		SettingsDetectFailed:                "Failed to fetch models. Check Service URL and API Key.",
		SettingsTestAI:                      "Test Connection",
		SettingsTestSpeech:                  "Test Voice",
		SettingsCheckModel:                  "Test model",
		SettingsCheckModelHint:              "Send a short message to check the model’s reply.",
		SettingsCheckListHint:               "No model selected. Only the model list will be tested.",
		SettingsSpeechSample:                "Hello, this is a voice test from Kairo.",
		SettingsChecking:                    "Testing…",
		SettingsCheckOK:                     "Test passed",
		SettingsSpeechPlayed:                "Preview finished",
		SettingsCheckFailed:                 "Test failed. Check the URL, key and model.",
		SettingsSpeechFailed:                "Preview failed. Check the service settings and audio output.",
		SettingsCheckAudio:                  "Unsupported or incomplete audio data.",
		SettingsCheckTimeout:                "Request timed out. Try again later.",
		SettingsModelVision:                 "Vision",
		SettingsModelText:                   "Text",
		SettingsUseTextModel:                "Use as Text",
		SettingsUseVisionModel:              "Use as Vision",
		SettingsSave:                        "Save",
		SettingsSaved:                       "Saved and applied",
		SettingsSaveFailed:                  "Save failed",
		SettingsCredentialsLocked:           "Check that config.json and .credentials.key match and the folder is writable.",
		SettingsCredentialsImport:           "Could not read the old Keychain item. Restart to retry, or re-enter your keys and save. Saving switches to local storage and leaves the old item intact.",
		SettingsCredentialsRetained:         "Kairo now uses the encrypted local configuration. The old Keychain item could not be fully migrated or removed. Check your services before deleting it manually.",
		SettingsShortcutCapture:             "Capture Area",
		SettingsShortcutScreenshotTranslate: "Screenshot Translate",
		SettingsShortcutSilentOCR:           "Silent OCR",
		SettingsShortcutGrabTranslate:       "Translate Selection",

		SettingsShortcutScreenshotAI:        "Screenshot AI",
		SettingsShortcutPinFromClipboard:    "Pin Clipboard",
		SettingsShortcutTogglePins:          "Toggle All Pins",
		SettingsShortcutCaptions:            "Start or Stop Live Captions",
		SettingsShortcutCaptionPause:        "Pause or Resume Live Captions",
		SettingsShortcutCaptionLock:         "Lock or Unlock the Caption Window",
		SettingsShortcutCaptionMode:         "Cycle Caption Mode",
		SettingsShortcutInvalid:             "Shortcut must use 2–3 keys (1–2 modifiers + 1 key)",
		SettingsShortcutConflict:            "Shortcut conflicts with another action",
		SettingsShortcutHint:                "Click a shortcut box and press 2–3 keys to record (supports ⌘ / ⌥ / ⌃ / ⇧). Conflicts are detected automatically.",
		SettingsPermissionScreenRecording:   "Screen Recording",
		SettingsPermissionAccessibility:     "Accessibility",
		SettingsPermissionGranted:           "Granted",
		SettingsPermissionNotGranted:        "Not granted",
		SettingsPermissionRefresh:           "Refresh Status",
		SettingsPermissionRefreshing:        "Refreshing…",
		SettingsPermissionOpenScreen:        "Open System Settings (Screen Recording)",
		SettingsPermissionOpenAccessibility: "Open System Settings (Accessibility)",
		SettingsPermissionFailed:            "Permission status unavailable",
		SettingsPinFollowSpaces:             "Follow All Spaces for Pins",
		SettingsActions:                     "Actions",
		SettingsActionsBuiltin:              "Built-in Actions",
		SettingsActionsCustom:               "Custom Actions",
		SettingsActionsBuiltinHint:          "Built-in actions are read-only and appear in result panels and pin menus",
		SettingsActionAdd:                   "Add Action",
		SettingsActionName:                  "Action Name",
		SettingsActionPrompt:                "System Prompt",
		SettingsActionSupportsText:          "Supports Text",
		SettingsActionSupportsImage:         "Supports Image",
		SettingsActionShortcut:              "Shortcut (optional)",
		SettingsActionDelete:                "Delete Action",
		SettingsActionNamePlaceholder:       "e.g. Rewrite as slang",
		SettingsActionPromptPlaceholder:     "Describe how this action should process input",
		SettingsActionShortcutPlaceholder:   "Record shortcut",
		SettingsActionErrorName:             "AI action name is required",
		SettingsActionErrorPrompt:           "AI action prompt is required",
		SettingsActionErrorShortcutFormat:   "Invalid AI action shortcut format",
		SettingsActionErrorShortcutConflict: "AI action shortcut conflicts with another shortcut",
		SettingsActionErrorSave:             "Failed to save AI actions",
		SettingsLaunchAtLogin:               "Launch at Login",
		SettingsTranslationEngines:          "Translation Engines",
		SettingsTranslationEnginesHint:      "Switch between enabled services in the translation panel.",
		SettingsEngineAdd:                   "Add Engine",
		SettingsEngineName:                  "Engine Name",
		SettingsEngineType:                  "Engine Type",
		SettingsEngineBaseURL:               "Base URL",
		SettingsEngineModel:                 "Model",
		SettingsEngineEnabled:               "Enabled",
		SettingsEngineDelete:                "Delete Engine",
		SettingsEngineKey:                   "API Key",
		SettingsEngineKeyConfigured:         "Configured (••••••••)",
		SettingsEngineKeyNotConfigured:      "Not configured",
		SettingsEngineKeySet:                "Save",
		SettingsEngineKeyClear:              "Clear",
		SettingsEngineKeyPlaceholder:        "Enter API key",
		SettingsEngineKeySaved:              "API Key saved",
		SettingsEngineKeyCleared:            "API Key cleared",
		SettingsEngineKeyFailed:             "Failed to save API Key",
		SettingsEngineNamePlaceholder:       "e.g. OpenAI",
		SettingsEngineErrorName:             "Translation engine name is required",
		SettingsEngineErrorType:             "Invalid translation engine type",
		SettingsEngineErrorDuplicate:        "Duplicate translation engine ID",
		SettingsEngineTypeOpenAI:            "OpenAI",
		SettingsEngineTypeResponses:         "Responses",
		SettingsSearchPlaceholder:           "Search",
		SettingsGroupBasics:                 "Basics",
		SettingsGroupCapture:                "Capture & Output",
		SettingsGroupTools:                  "Smart Tools",
		SettingsGroupOther:                  "Other",
		SettingsGeneralPin:                  "Pin Windows",
		SettingsPinOpacityDesc:              "Default opacity applied to newly created pin windows.",
		SettingsPinFollowSpacesDesc:         "Keep pinned screenshots visible across all desktop Spaces.",
		SettingsLaunchAtLoginDesc:           "Automatically start Kairo in the background when you log in.",
		SettingsLoginOpen:                   "Open Login Items…",
		SettingsLoginApproval:               "Allow Kairo in System Settings under Login Items.",
		SettingsLoginUnavailable:            "Cannot read login items. Open Kairo from Applications.",
		SettingsLoginNotFound:               "No login item found. Enable and save to register Kairo.",
		SettingsLoginLegacy:                 "The old login item is still active. Reopen Kairo from Applications to retry migration.",
		SettingsLoginFailed:                 "Cannot update login items. Open Kairo from Applications and try again.",
		SettingsLoginMigrationFailed:        "Could not migrate the old login item. Move Kairo to Applications, reopen it and check Login Items in System Settings.",
		SettingsModelService:                "Provider & Connection",
		SettingsModelDefaults:               "Default Models & Target",
		SettingsModelDetectDesc:             "Fetch available models from the endpoint's /v1/models.",
		SettingsPermissionScreenDesc:        "Screenshots, pins, and OCR use screen recording. Live Captions uses system audio recording.",
		SettingsPermissionAccessibilityDesc: "Allows global shortcuts, text selection grab, and window actions.",
		SettingsPermissionOpen:              "Open…",
		SettingsPermissionGrant:             "Grant Access…",
		SettingsBackup:                      "Backup",
		BackupExport:                        "Export",
		BackupExportTitle:                   "Export backup",
		BackupExportHint:                    "Combine the selected saved settings in one .kairo file.",
		BackupExportButton:                  "Export…",
		BackupModels:                        "Models, translation & OCR",
		BackupSelectAll:                     "Select all",
		BackupDeselectAll:                   "Deselect all",
		BackupExclusions:                    "Not included",
		BackupExcludedItems:                 "API keys, custom speech scripts, image upload settings, system permissions and screenshots",
		BackupImport:                        "Import",
		BackupFile:                          "Backup file",
		BackupImportHint:                    "Choose a .kairo file, review the groups, then click Save to apply.",
		BackupChoose:                        "Choose…",
		BackupConfirm:                       "Import these preferences?",
		BackupConfirmDetail:                 "These groups will replace your current edits. Review endpoints and shortcuts before saving. Local keys are reused only for matching services.",
		BackupExported:                      "Backup exported",
		BackupImported:                      "Backup loaded. Review the settings and click Save.",
		BackupExportFailed:                  "Export failed. Check the destination folder.",
		BackupImportFailed:                  "Check the backup file, version and shortcut conflicts.",
		SettingsAbout:                       "About",
		SettingsAboutTagline:                "Native macOS screenshot, pin, OCR, and local AI productivity tool.",
		SettingsAboutLinks:                  "Links",
		SettingsAboutGitHub:                 "GitHub",
		SettingsAboutLicense:                "License",
		SettingsAboutVersion:                "Version %s",
		SettingsProviders:                   "AI Models",
		SettingsProviderAdd:                 "Add Provider",
		SettingsProviderDelete:              "Delete Provider",
		SettingsProviderName:                "Provider Name",
		SettingsProviderNamePlaceholder:     "e.g. OpenAI / DeepSeek",
		SettingsProviderModels:              "Models",
		SettingsProviderModelAdd:            "Add Model",
		SettingsProviderModelPlaceholder:    "Model ID, e.g. gpt-4o-mini",
		SettingsProviderModelVision:         "Vision",
		SettingsProviderErrorName:           "Provider name is required",
		SettingsProviderHint:                "Providers and models added here are shared across Translate, OCR, and Actions.",
		SettingsProvidersEmpty:              "Add OpenAI or Responses endpoints and models for Translate, OCR, and Actions.",
		SettingsProvidersEmptyTitle:         "No AI Providers Configured",
		SettingsTranslate:                   "Translate",
		SettingsTranslateHeroDesc:           "Translate selected text or a screen region.",
		SettingsTranslateEngine:             "Translation Services",
		SettingsTranslateEngineDesc:         "Choose the AI model used for translations.",
		SettingsTranslateSystem:             "Offline Translation",
		SettingsTranslateHint:               "Apple offline translation requires macOS 15+ and installed languages. One service runs at a time. Switch services in the translation panel.",
		SettingsOCR:                         "Text Recognition",
		SettingsOCRHeroDesc:                 "Extract text from captures and pins. Apple Vision also reads barcodes, tables and code.",
		SettingsOCREngine:                   "Recognition Engine",
		SettingsOCREngineDesc:               "Offline by default. Vision models send images to the selected service.",
		SettingsOCRSystem:                   "Apple Vision (Offline)",
		SettingsOCRHint:                     "Silent copy, batch OCR and sensitive-line masking always use local Vision.",
		SettingsCapture:                     "Capture",
		SettingsSpeech:                      "Text to Speech",
		SettingsCaptions:                    "Live Captions",
		CaptionRecognition:                  "Audio source and speech recognition",
		CaptionApplication:                  "Audio source",
		CaptionApplicationHint:              "Capture playback directly from all apps except Kairo, or choose one running app.",
		CaptionAllApps:                      "System audio (all apps)",
		CaptionAppUnavailable:               "Selected app unavailable. Open it or choose another.",
		CaptionProvider:                     "Provider",
		CaptionAppleSpeech:                  "Apple Speech (on device)",
		CaptionRealtime:                     "OpenAI Realtime / compatible",
		CaptionSourceLanguage:               "Source language",
		CaptionLanguages:                    "Download languages",
		CaptionSearchLanguage:               "Search languages or regions, e.g. Japanese, ja-JP",
		CaptionNoLanguage:                   "No matching languages",
		CaptionInstalled:                    "Installed",
		CaptionDownload:                     "Download and use",
		CaptionDownloading:                  "Downloading",
		CaptionAssetFailed:                  "Check your connection and free space, then retry.",
		CaptionAssetLimit:                   "Reservation limit reached. Release another language first.",
		CaptionAssetHint:                    "Downloads speech models from Apple and switches the source language when ready. Release a reservation to free a slot. macOS manages the files.",
		CaptionAssetRelease:                 "Release reservation",
		CaptionAssetReleased:                "Reservation released",
		CaptionAssetRefresh:                 "Refresh languages",
		CaptionAppleUnavailable:             "On-device recognition is unavailable for this language. Choose an installed language or switch providers manually.",
		CaptionAppleHint:                    "Audio stays on this Mac. System audio recording access is required. Older macOS versions also require speech recognition access. Online editing and translation receive text when enabled.",
		CaptionAudioHint:                    "Start captions from the menu bar. Once you confirm, Kairo sends the selected system audio to the recognition service. This requires system audio recording permission.",
		CaptionEndpoint:                     "WebSocket URL",
		CaptionEndpointHint:                 "Enter the full wss:// URL for an OpenAI Realtime compatible service. Changing the URL clears the API key.",
		CaptionModel:                        "Speech model",
		CaptionLanguage:                     "Language",
		CaptionLanguageHint:                 "Auto-detect or enter an ISO 639-1 code, e.g. en",
		CaptionKeyRequired:                  "Enter an API key to use OpenAI speech recognition.",
		CaptionInvalidASR:                   "Check the WebSocket URL, API key, model, and two-letter language code.",
		CaptionPolish:                       "Polish captions with AI",
		CaptionPolishHint:                   "Send transcripts to the selected AI model to correct recognition errors and punctuation. Works with translation off.",
		CaptionPolishModel:                  "Editing model",
		CaptionDefaultModel:                 "Default text model",
		CaptionPrompt:                       "Additional instructions",
		CaptionPromptHint:                   "Optional, e.g. Keep the original spelling of product names.",
		CaptionMode:                         "Caption mode",
		CaptionBoth:                         "Original and translation",
		CaptionOriginalOnly:                 "Original only (translation off)",
		CaptionTranslationOnly:              "Translation only",
		CaptionTranslator:                   "Service",
		CaptionFirstService:                 "First available",
		CaptionApple:                        "Apple (offline)",
		CaptionNoService:                    "Enable a translation service first",
		CaptionTarget:                       "Target language",
		CaptionTranslationHint:              "Online translation receives phrases, full sentences and adjacent context for revisions. Extra calls may cost more. Apple translates on this Mac with downloaded language packs.",
		CaptionTranslationOff:               "Translation is off. Kairo sends no text to the translation service.",
		CaptionPreview:                      "Caption style · Local preview",
		CaptionSampleOriginal:               "Welcome back!",
		CaptionSampleTranslation:            "欢迎回来！",
		CaptionBackground:                   "Background and opacity",
		CaptionColorHint:                    "Enter colors as #RRGGBB, for example #FFEBAD.",
		CaptionReverse:                      "Show translation first",
		CaptionOutline:                      "Outline text",
		CaptionBold:                         "Bold text",
		CaptionResetStyle:                   "Reset caption style",
		SettingsSpeechService:               "Service",
		SettingsSpeechHint:                  "Online services receive the spoken text. Kairo falls back to macOS speech on failure. API keys are encrypted in the local configuration.",
		SettingsSpeechCustom:                "Custom (moejs)",
		SettingsSpeechScript:                "Export buildRequest(task) returning headers, body and audioPath. Leave audioPath empty for raw audio.",
		SettingsSpeechInvalid:               "Check the speech endpoint, model, voice, app ID or custom script.",
		SettingsSpeechVoice:                 "Voice",
		SettingsSpeechModel:                 "Speech model",
		SettingsSpeechVolc:                  "Volcengine",
		SettingsSpeechSelect:                "Select a speech provider",
		SettingsSpeechSelectVoice:           "Select a voice",
		SettingsSpeechAppIDPlaceholder:      "Enter your Volcengine App ID",
		SettingsSpeechTokenPlaceholder:      "Enter your Volcengine access token",
		SettingsVoiceZH:                     "Chinese voice",
		SettingsVoiceEN:                     "English voice",
		SettingsRate:                        "Speed",
		SettingsPitch:                       "Pitch adjustment",
		SettingsVolume:                      "Volume adjustment",
		SettingsTemplateInvalid:             "Check capture template names and colors (#RRGGBB).",
		SettingsTemplates:                   "Background templates",
		SettingsTemplateName:                "Template name",
		SettingsTemplateGradient:            "Gradient",
		SettingsTemplateColors:              "Background colors",
		SettingsTemplatePadding:             "Padding",
		SettingsTemplateRadius:              "Corner radius",
		SettingsTemplateBlur:                "Shadow blur (0 disables)",
		SettingsTemplateOffset:              "Shadow offset",
		SettingsTemplateShadow:              "Shadow color",
		SettingsTemplateReset:               "Reset this template",
		SettingsPin:                         "Pin",
		SettingsOutput:                      "Output",
		SettingsActionsEmpty:                "No custom actions yet. Add reusable prompts to process text or screenshots in one click.",
		SettingsShortcutsReset:              "Reset Defaults",
		SettingsAppearance:                  "Appearance",
		SettingsAppearanceSystem:            "System",
		SettingsAppearanceLight:             "Light",
		SettingsAppearanceDark:              "Dark",
		SettingsModelsSelectPlaceholder:     "Select models",
		SettingsModelsSelectedCount:         "%d selected",
		SettingsModelsSearchPlaceholder:     "Search models…",

		ErrorSelectionCanceled:   "selection canceled",
		ErrorSelectionTimedOut:   "Reading selected text timed out",
		ErrorSelectionFailed:     "selection failed",
		ErrorSelectionPermission: "Accessibility permission required. Enable Kairo in System Settings → Privacy & Security → Accessibility.",
		ErrorTranslateEmpty:      "No text to translate",
		ErrorTranslateFailed:     "Translation failed",
	},
}

// Translate returns the dictionary entry for key in locale, falling back to
// English and then to the key itself.
func Translate(locale Locale, key Key) string {
	if dict, ok := dictionaries[locale]; ok {
		if value, ok := dict[key]; ok && value != "" {
			return value
		}
	}
	if value, ok := dictionaries[LocaleEN][key]; ok && value != "" {
		return value
	}
	return string(key)
}

// DictionaryFor returns a copy of the dictionary for locale.
func DictionaryFor(locale Locale) map[Key]string {
	src := dictionaries[locale]
	out := make(map[Key]string, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}
