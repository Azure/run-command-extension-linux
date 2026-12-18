# Azure RunCommand Extension for Linux (1.0.0) 
[![Build Status](https://travis-ci.com/Azure/run-command-extension-linux.svg?token=ksGxxYRn7Qpr4tJ2zxqq&branch=master)](https://travis-ci.com/Azure/run-command-extension-linux.svg?token=ksGxxYRn7Qpr4tJ2zxqq)

This documentation is current for version 1.0.0 and above.

RunCommand extension runs scripts on VMs send by the RunCommand operation to a Linux VM.
These scripts can be used to bootstrap/install software, run administrative tasks, or run
automation tasks. RunCommand can run an inline script you specify or
download a script file from the Internet or Azure Storage.
The extension is intended to be used internally and should not be directly deployed by the clients.

For local build and disposable Azure VM validation, see the
[action RunCommand test harness](TestScripts/README.md).

## Error clarifications (UserErrors)

Existing handler failures include an `ErrorClarification` entry in the status
`substatus` array, matching managed RunCommand's status format. The small error
wrapper and status types are implemented locally, without adding dependencies.
Positive codes indicate customer input or VM state; negative
codes indicate extension bugs. Codes and their names are listed in
[pkg/errorutil/codes.go](pkg/errorutil/codes.go). Each code has exactly one
assignment site; do not reuse or renumber existing codes.

Clarifications add metadata only: status messages, exit codes, validation,
retries, and execution behavior are unchanged. In particular, script execution
failures still result in a successful Enable status, with the original output.
Errors that were previously only logged or ignored remain so; failures before
status reporting is available do not introduce new status writes.

-----
This project has adopted the [Microsoft Open Source Code of Conduct](https://opensource.microsoft.com/codeofconduct/). For more information see the [Code of Conduct FAQ](https://opensource.microsoft.com/codeofconduct/faq/) or contact [opencode@microsoft.com](mailto:opencode@microsoft.com) with any additional questions or comments.
