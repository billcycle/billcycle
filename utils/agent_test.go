// Copyright 2026 The BillCycle Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package utils_test

import (
	"testing"

	"github.com/billcycle/billcycle/utils"
)

// Each browser is named by its own name and what it runs on, though every
// user agent names other browsers too, and one that says nothing known is a
// computer with no name.
func TestReadAgent(t *testing.T) {
	for _, tt := range []struct {
		name, ua string
		want     utils.Agent
	}{
		{"Chrome on a Mac", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
			utils.Agent{Browser: "Chrome", System: "mac", Device: "computer"}},
		{"Safari on a Mac", "Mozilla/5.0 (Macintosh; Intel Mac OS X 15_2) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.2 Safari/605.1.15",
			utils.Agent{Browser: "Safari", System: "mac", Device: "computer"}},
		{"Safari on an iPhone", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.2 Mobile/15E148 Safari/604.1",
			utils.Agent{Browser: "Safari", System: "iphone", Device: "phone"}},
		{"Safari on an iPad", "Mozilla/5.0 (iPad; CPU OS 17_7 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.7 Mobile/15E148 Safari/604.1",
			utils.Agent{Browser: "Safari", System: "ipad", Device: "tablet"}},
		{"Chrome on an iPhone", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/131.0.6778.73 Mobile/15E148 Safari/604.1",
			utils.Agent{Browser: "Chrome", System: "iphone", Device: "phone"}},
		{"Firefox on an iPhone", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) FxiOS/133.0 Mobile/15E148 Safari/605.1.15",
			utils.Agent{Browser: "Firefox", System: "iphone", Device: "phone"}},
		{"Edge on an iPhone", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) EdgiOS/131.0.2903.92 Version/18.0 Mobile/15E148 Safari/604.1",
			utils.Agent{Browser: "Edge", System: "iphone", Device: "phone"}},
		{"Edge on Windows", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0",
			utils.Agent{Browser: "Edge", System: "windows", Device: "computer"}},
		{"Edge on Android", "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36 EdgA/131.0.0.0",
			utils.Agent{Browser: "Edge", System: "android", Device: "phone"}},
		{"Opera on Windows", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 OPR/116.0.0.0",
			utils.Agent{Browser: "Opera", System: "windows", Device: "computer"}},
		{"an old Opera", "Opera/9.80 (Windows NT 6.1) Presto/2.12.388 Version/12.18",
			utils.Agent{Browser: "Opera", System: "windows", Device: "computer"}},
		{"Samsung Internet", "Mozilla/5.0 (Linux; Android 14; SM-S918B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/26.0 Chrome/122.0.0.0 Mobile Safari/537.36",
			utils.Agent{Browser: "Samsung Internet", System: "android", Device: "phone"}},
		{"Chrome on an Android phone", "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36",
			utils.Agent{Browser: "Chrome", System: "android", Device: "phone"}},
		{"Chrome on an Android tablet", "Mozilla/5.0 (Linux; Android 14; SM-X710) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
			utils.Agent{Browser: "Chrome", System: "android", Device: "tablet"}},
		{"Firefox on Linux", "Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0",
			utils.Agent{Browser: "Firefox", System: "linux", Device: "computer"}},
		{"Chrome on ChromeOS", "Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
			utils.Agent{Browser: "Chrome", System: "chromeos", Device: "computer"}},
		{"a Windows tablet", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; Tablet PC 2.0; rv:133.0) Gecko/20100101 Firefox/133.0",
			utils.Agent{Browser: "Firefox", System: "windows", Device: "tablet"}},
		{"a program", "curl/8.7.1", utils.Agent{Device: "computer"}},
		{"nothing", "", utils.Agent{Device: "computer"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := utils.ReadAgent(tt.ua); got != tt.want {
				t.Errorf("ReadAgent = %+v, want %+v", got, tt.want)
			}
		})
	}
}
