package iplocationservice

import (
	"bytes"
	"encoding/binary"
	"errors"
	"mime/multipart"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/iplocation"
	"github.com/leancodebox/GooseForum/app/models/filemodel/filedata"
	"github.com/leancodebox/GooseForum/app/models/filemodel/storageprofile"
	"github.com/leancodebox/GooseForum/app/models/forum/authsessions"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/filestorage"
	"gorm.io/gorm"
)

// A single IPv4 range covering 8.8.x.x, without bundling a vendor database.
func testXDB() []byte {
	return testXDBRegion("Australia|Victoria|Melbourne|0|AU")
}

func testXDBRegion(region string) []byte {
	const base = 256 + 65536*8
	index := base + len(region)
	const vector = 256 + (8*256+8)*8
	data := make([]byte, index+14)
	data[0], data[2], data[16], data[18] = 3, 1, 4, 4
	for _, off := range []int{8, 12, vector, vector + 4} {
		binary.LittleEndian.PutUint32(data[off:], uint32(index))
	}
	copy(data[base:], region)
	binary.LittleEndian.PutUint32(data[index+4:], 0xffffffff)
	binary.LittleEndian.PutUint16(data[index+8:], uint16(len(region)))
	binary.LittleEndian.PutUint32(data[index+10:], base)
	return data
}

func TestDatabaseLifecycle(t *testing.T) {
	ctx := t.Context()
	db := dbconnect.Connect()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.AutoMigrate(&pageConfig.Entity{}, &authsessions.Log{}))
	must(storageprofile.DB().AutoMigrate(&storageprofile.Settings{}, &storageprofile.Connection{}, &filedata.Entity{}))
	must(filestorage.Initialize(ctx))
	must(hotdataserve.StartPageConfigs(ctx))
	Start(ctx)
	formFor := func(provider, revision string, data []byte) *multipart.Form {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		must(w.WriteField("provider", provider))
		must(w.WriteField("revision", revision))
		if data != nil {
			dst, err := w.CreateFormFile("v4", "test.xdb")
			must(err)
			_, err = dst.Write(data)
			must(err)
		}
		must(w.Close())
		form, err := multipart.NewReader(&buf, w.Boundary()).ReadForm(1 << 20)
		must(err)
		t.Cleanup(func() { form.RemoveAll() })
		return form
	}
	save := func(provider, revision string, data []byte) error {
		return Save(ctx, 1, formFor(provider, revision, data))
	}
	wait := func(ready func() bool) {
		t.Helper()
		for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
			if ready() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timeout, status: %+v", Current())
	}
	must(save("ip2region", Current().Revision, testXDB()))
	wait(func() bool { return Current().State == "ready" })
	status := Current()
	if status.ActiveRevision == "" || status.ActiveRevision != status.Revision {
		t.Fatal(status)
	}
	if err := save("off", "", nil); !errors.Is(err, pageConfig.ErrSettingsConflict) {
		t.Fatal(err)
	}
	if err := save("ip2region", status.Revision, []byte("broken")); !errors.Is(err, iplocation.ErrDatabase) {
		t.Fatal(err)
	}

	row := authsessions.Log{ClientIP: "8.8.8.8", UserId: 1}
	must(authsessions.CreateSecurityLog(&row))
	Enqueue(row.Id, row.ClientIP)
	wait(func() bool {
		var log authsessions.Log
		must(db.First(&log, row.Id).Error)
		return log.Location != nil && log.Location.CountryCode == "AU"
	})

	// The metadata survives file corruption. Re-uploading the original bytes must repair it.
	oldFile := status.Files["v4"]
	oldName := objectName(oldFile)
	corrupt := testXDB()
	corrupt[len(corrupt)-1] ^= 1
	must(filedata.UpdateFileContent(ctx, oldName, corrupt))
	if _, err := read(ctx, oldFile); !errors.Is(err, iplocation.ErrDatabase) {
		t.Fatalf("damaged object accepted: %v", err)
	}
	must(save("ip2region", status.Revision, testXDB()))
	wait(func() bool { return Current().State == "ready" })
	status = Current()
	if status.Files["v4"].Digest != oldFile.Digest || objectName(status.Files["v4"]) == oldName {
		t.Fatal("re-upload reused damaged storage")
	}
	if _, err := filestorage.Attachments().Stat(ctx, oldName); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("obsolete object not retired: %v", err)
	}

	const rawRegion = "北美洲|美国||||谷歌云|AS15169"
	form := formFor("ip2region", status.Revision, testXDBRegion(rawRegion))
	form.Value["ip"] = []string{"8.8.8.8"}
	form.Value["xdbFormat"] = []string{"official"}
	preview, err := Preview(ctx, form)
	must(err)
	if !preview.Mismatch || preview.Raw != rawRegion || preview.Location != nil {
		t.Fatal(preview)
	}
	if err = Save(ctx, 1, form); !errors.Is(err, iplocation.ErrXDBColumns) {
		t.Fatal(err)
	}
	form.Value["xdbFormat"] = []string{"geocn"}
	preview, err = Preview(ctx, form)
	must(err)
	if preview.Mismatch || preview.Location == nil || preview.Location.ASN != 15169 || Current().Revision != status.Revision {
		t.Fatal(preview)
	}
	must(Save(ctx, 1, form))
	wait(func() bool { return Current().State == "ready" })
	if loc := Lookup(ctx, row.ClientIP); loc == nil || loc.ISP != "谷歌云" {
		t.Fatal(loc)
	}
	form = formFor("ip2region", Current().Revision, nil)
	form.Value["xdbFormat"] = []string{"custom"}
	form.Value["xdbField"] = []string{"ignore", "country", "ignore", "city", "district", "organization", "asn"}
	must(Save(ctx, 1, form))
	wait(func() bool { return Current().State == "ready" })
	must(save("off", Current().Revision, nil))
	must(save("ip2region", Current().Revision, nil))
	wait(func() bool { return Current().State == "ready" })
	if loc := Lookup(ctx, row.ClientIP); loc == nil || loc.Organization != "谷歌云" || loc.ISP != "" || loc.ASN != 15169 {
		t.Fatal(loc)
	}
	status = Current()

	// Simulate another node publishing a revision with an unavailable file.
	_, raw, err := settings()
	must(err)
	must(pageConfig.SaveVersionedSettings(pageConfig.IPLocationSettings, raw, `{"provider":"ip2region","revision":"missing"}`))
	must(hotdataserve.PageConfigsChanged(ctx))
	wait(func() bool { return Current().State == "error" })
	if loc := Lookup(ctx, row.ClientIP); loc == nil || loc.Organization != "谷歌云" || Current().ActiveRevision != status.Revision {
		t.Fatal(loc)
	}
	must(save("off", "missing", nil))
	if Current().State != "off" || Current().ActiveRevision != "" || Lookup(ctx, row.ClientIP) != nil {
		t.Fatal("disabled lookup")
	}
	_, raw, err = settings()
	must(err)
	must(pageConfig.SaveVersionedSettings(pageConfig.IPLocationSettings, raw, `{"provider":`))
	must(hotdataserve.PageConfigsChanged(ctx))
	broken := Current()
	if broken.State != "error" || broken.Revision == "" {
		t.Fatalf("malformed config: %+v", broken)
	}
	if err := save("off", status.Revision, nil); !errors.Is(err, pageConfig.ErrSettingsConflict) {
		t.Fatalf("stale reset accepted: %v", err)
	}
	must(save("off", broken.Revision, nil))
	if Current().State != "off" {
		t.Fatal("failed to reset malformed configuration")
	}
}

func TestXDBPro(t *testing.T) {
	const raw = "亚洲|中国|浙江|杭州|西湖|电信|120.1|30.2|330106|0571|310000|Asia/Shanghai|CNY|AS4134|DYN|11|CHXX0000|CN"
	db, err := iplocation.OpenMappedXDB(testXDBRegion(raw), nil, "pro", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ip, _ := iplocation.PublicIP("8.8.8.8")
	result, err := db.Preview(t.Context(), ip)
	loc := result.Location
	if err != nil || result.Mismatch || result.Raw != raw || loc == nil || loc.Country != "中国" || loc.Region["und"] != "浙江" || loc.City["und"] != "杭州" || loc.District != "西湖" || loc.ISP != "电信" || loc.ASN != 4134 || loc.CountryCode != "CN" {
		t.Fatalf("location=%+v err=%v", loc, err)
	}
	if _, err = iplocation.OpenMappedXDB(testXDB(), nil, "pro", nil, false); !errors.Is(err, iplocation.ErrXDBColumns) {
		t.Fatal(err)
	}
}
