// Copyright 2025 MCTL Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package connector

// refusal_result.go says which refused calls the worker's model is told
// about (#1521). Such a refusal is still a refusal: the same status, the
// same "stop" reason, the same audit entry. The answer additionally holds
// one fixed sentence, and a worker that reads it gives it to the model as
// a tool error and goes on with the run, so that the model can correct the
// call or tell the principal what happened. Without the sentence the run
// ends.

// cardRefusalOutputs holds the sentence of every reason the model is told.
// It is an allowlist: a reason that is not here, a new one included, ends
// the run. A reason belongs here only if the card path decides it from the
// content of the call, or from being unable to read the call's target,
// before any approval or card exists and with nothing dispatched. Nothing
// about authority, consent, the action gate, a switch, the connection, the
// lease, the budget, the principal, taint, the audit log or an internal
// fault does.
//
// The sentences are constants: they never hold text from a server, a
// device name, an argument of the call or an error.
//
// The map is consulted for the card path's own refusal only
// (Dispatcher.ServeHTTP, Cards.Emit). The same reason from anywhere else,
// a malformed request or the outcome of a lowered call, ends the run.
var cardRefusalOutputs = map[string]string{
	ReasonBadRequest: "Refused, nothing was changed and no approval card was sent: the arguments do not fit this tool. " +
		"Check which arguments it takes and which it requires.",
	ReasonDeviceNotListed: "Refused, nothing was changed and no approval card was sent: the device is missing or is not " +
		"the exact id of a listed device that this tool takes. The device argument must be an id from alice_list_devices; " +
		"a name or a room is not an id, and no room argument is accepted.",
	ReasonDevicesUnreadable: "Refused, nothing was changed and no approval card was sent: the device list could not be " +
		"read, so the device could not be checked. This does not mean that the device does not exist.",
	ReasonValueNotAllowed: "Refused, nothing was changed and no approval card was sent: a value is not allowed. A number " +
		"must be a plain integer in range (volume 1 to 10, brightness 1 to 100, color temperature 1500 to 6500), a choice " +
		"must be one the tool's schema lists, and a wall switch takes only state.",
	ReasonQueryNotAllowed: "Refused, nothing was changed and no approval card was sent: the music query is not allowed. " +
		"It must only name the music, in at most 8 words of Latin or Russian letters and digits, without command words " +
		"or the assistant's name.",
}

// MaxRefusalOutputBytes bounds such a sentence. The worker holds the same
// bound and ends the run on a longer one
// (agentworker.PAMaxRefusalBytes; a test keeps the two equal).
const MaxRefusalOutputBytes = 512
