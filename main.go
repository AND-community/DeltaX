// AND eklentisi: DeltaX — gruplar kurup kendi sürüm kontrol sistemiyle
// birlikte proje geliştirmeyi sağlar. Kodun tamamı eklenti paketindedir;
// AND'ın mobil uygulaması aynı paketi kendi sürecine katar (bkz.
// eklenti/gomulu.go).
//
// Derleme:
//
//	go build -o and-plugin-DeltaX[.exe] ./Eklentiler/DeltaX
package main

import "github.com/lucian95511/and/Eklentiler/DeltaX/eklenti"

func main() { eklenti.Main() }
