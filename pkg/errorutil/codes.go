package errorutil

// Codes are stable and belong to exactly one assignment site. Positive codes
// describe customer input or VM state; negative codes describe extension bugs.
const (
	CreateDataDirectory            = 1
	RemoveDataDirectory            = 2
	ReadSequence                   = 3
	SaveSequence                   = 4
	CreateOutputDirectory          = 5
	MissingCommand                 = 6
	DuplicateCommand               = 7
	DuplicateScript                = 8
	CommandAndScript               = 9
	PartialStorageCredentials      = 10
	ReadSettingsFile               = 11
	InvalidSettingsJSON            = 12
	InvalidRuntimeSettingsCount    = 13
	MissingCertificateThumbprint   = 14
	InvalidProtectedSettingsBase64 = 15
	DecryptProtectedSettings       = 16
	InvalidDecryptedSettingsJSON   = 17
	InvalidSettingsDocument        = 18
	SettingsSchemaViolation        = 19
	InvalidFileURL                 = 20
	MissingURLFileName             = 21
	InvalidBlobURL                 = 22
	UnsupportedBlobScheme          = 23
	InvalidBlobHost                = 24
	InvalidBlobHostFormat          = 25
	MissingBlobEndpoint            = 26
	MissingBlobName                = 27
	CreateDownloadFile             = 28
	CreateDownloadRequest          = 29
	DownloadRequest                = 30
	DownloadHTTPStatus             = 31
	WriteDownloadFile              = 32
	StorageClient                  = 33
	InspectScriptFile              = 35
	ReadScriptFile                 = 36
	PostprocessScriptFile          = 37
	ScriptTooLarge                 = 38
	InvalidScriptBase64            = 39
	CreateScriptFile               = 40
	DecompressScript               = 41
	OpenStdout                     = 42
	OpenStderr                     = 43
	CommandExit                    = 44
	StartCommand                   = 45

	MarshalPublicSettings      = -1
	MarshalProtectedSettings   = -2
	UnmarshalPublicSettings    = -3
	LoadSettingsSchema         = -4
	UnmarshalProtectedSettings = -5
	StorageSAS                 = -6
)
