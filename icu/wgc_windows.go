//go:build windows

package icu

import (
	"fmt"
	"image"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	combase = windows.NewLazySystemDLL("combase.dll")
	d3d11   = windows.NewLazySystemDLL("d3d11.dll")

	procRoInitialize           = combase.NewProc("RoInitialize")
	procRoUninitialize         = combase.NewProc("RoUninitialize")
	procRoGetActivationFactory = combase.NewProc("RoGetActivationFactory")
	procWinCreateString        = combase.NewProc("WindowsCreateString")
	procWinDeleteString        = combase.NewProc("WindowsDeleteString")

	procD3D11CreateDevice                    = d3d11.NewProc("D3D11CreateDevice")
	procCreateDirect3D11DeviceFromDXGIDevice = d3d11.NewProc("CreateDirect3D11DeviceFromDXGIDevice")
)

var (
	// IGraphicsCaptureItemInterop {3628e81b-3cac-4c60-b7f4-23ce0e0c3356}
	iidGraphicsCaptureItemInterop = windows.GUID{Data1: 0x3628e81b, Data2: 0x3cac, Data3: 0x4c60, Data4: [8]byte{0xb7, 0xf4, 0x23, 0xce, 0x0e, 0x0c, 0x33, 0x56}}
	// IGraphicsCaptureItem {79c3f95b-31f7-4ec2-a464-632ef5d30760}
	iidGraphicsCaptureItem = windows.GUID{Data1: 0x79c3f95b, Data2: 0x31f7, Data3: 0x4ec2, Data4: [8]byte{0xa4, 0x64, 0x63, 0x2e, 0xf5, 0xd3, 0x07, 0x60}}
	// IDirect3D11CaptureFramePoolStatics2 {589b103f-6bbc-5df5-a991-02e28b3b66d5}
	iidCaptureFramePoolStatics2 = windows.GUID{Data1: 0x589b103f, Data2: 0x6bbc, Data3: 0x5df5, Data4: [8]byte{0xa9, 0x91, 0x02, 0xe2, 0x8b, 0x3b, 0x66, 0xd5}}
	// IDirect3DDxgiInterfaceAccess {a9b3d012-3df2-4ee3-b8d1-8695f457d3c1}
	iidDXGIInterfaceAccess = windows.GUID{Data1: 0xa9b3d012, Data2: 0x3df2, Data3: 0x4ee3, Data4: [8]byte{0xb8, 0xd1, 0x86, 0x95, 0xf4, 0x57, 0xd3, 0xc1}}
	// IDXGIDevice {54ec77fa-1377-44e6-8c32-88fd5f44c84c}
	iidDXGIDevice = windows.GUID{Data1: 0x54ec77fa, Data2: 0x1377, Data3: 0x44e6, Data4: [8]byte{0x8c, 0x32, 0x88, 0xfd, 0x5f, 0x44, 0xc8, 0x4c}}
	// ID3D11Texture2D {6f15aaf2-d208-4e89-9ab4-489535d34f9c}
	iidD3D11Texture2D = windows.GUID{Data1: 0x6f15aaf2, Data2: 0xd208, Data3: 0x4e89, Data4: [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
	// IClosable {30d5a829-7fa4-4026-83bb-d75bae4ea99e}
	iidClosable = windows.GUID{Data1: 0x30d5a829, Data2: 0x7fa4, Data3: 0x4026, Data4: [8]byte{0x83, 0xbb, 0xd7, 0x5b, 0xae, 0x4e, 0xa9, 0x9e}}
	// IGraphicsCaptureSession2 {2c39ae40-7d2e-5044-804e-8b6799d4cf9e} (Win10 2004+: IsCursorCaptureEnabled)
	iidCaptureSession2 = windows.GUID{Data1: 0x2c39ae40, Data2: 0x7d2e, Data3: 0x5044, Data4: [8]byte{0x80, 0x4e, 0x8b, 0x67, 0x99, 0xd4, 0xcf, 0x9e}}
	// IGraphicsCaptureSession3 {f2cdd966-22ae-5ea1-9596-3a289344c3be} (Win11+: IsBorderRequired)
	iidCaptureSession3 = windows.GUID{Data1: 0xf2cdd966, Data2: 0x22ae, Data3: 0x5ea1, Data4: [8]byte{0x95, 0x96, 0x3a, 0x28, 0x93, 0x44, 0xc3, 0xbe}}
)

const (
	roInitMultithreaded = 1

	d3dDriverTypeHardware   = 1
	d3dCreateDeviceBGRA     = 0x20
	dxgiFormatB8G8R8A8Unorm = 87
	d3d11UsageStaging       = 3
	d3d11CPUAccessRead      = 0x20000
	d3d11MapRead            = 1

	wgcDrainInterval = 12 * time.Millisecond

	// Verified COM/WinRT vtable slots.
	slotQueryInterface              = 0
	slotRelease                     = 2
	slotInteropCreateForWindow      = 3
	slotCaptureItemGetSize          = 7
	slotFramePoolCreateFreeThreaded = 6
	slotFramePoolTryGetNextFrame    = 7
	slotFramePoolCreateSession      = 10
	slotCaptureSessionStart         = 6
	slotCaptureSession2PutCursor    = 7
	slotCaptureSession3PutBorder    = 7
	slotCaptureFrameGetSurface      = 6
	slotDXGIAccessGetInterface      = 3
	slotClosableClose               = 6
	slotD3D11DeviceCreateTexture2D  = 5
	slotD3D11DeviceGetRemovedReason = 39
	slotD3D11DeviceGetImmContext    = 40
	slotD3D11Tex2DGetDesc           = 10
	slotD3D11CtxMap                 = 14
	slotD3D11CtxUnmap               = 15
	slotD3D11CtxCopyResource        = 47
)

type wgcSizeInt32 struct {
	W, H int32
}

type d3d11Texture2DDesc struct {
	Width, Height  uint32
	MipLevels      uint32
	ArraySize      uint32
	Format         uint32
	SampleCount    uint32
	SampleQuality  uint32
	Usage          uint32
	BindFlags      uint32
	CPUAccessFlags uint32
	MiscFlags      uint32
}

type d3d11MappedSubresource struct {
	Data       unsafe.Pointer
	RowPitch   uint32
	DepthPitch uint32
}

func closeAndRelease(o uiaObj) {
	if o == nil {
		return
	}
	var closable uiaObj
	if callUIA(o, slotQueryInterface, uintptr(unsafe.Pointer(&iidClosable)), uintptr(unsafe.Pointer(&closable))) == 0 && closable != nil {
		callUIA(closable, slotClosableClose)
		releaseUIA(closable)
	}
	releaseUIA(o)
}

func makeHString(s string) (uintptr, error) {
	u := utf16.Encode([]rune(s))
	if len(u) == 0 {
		return 0, nil
	}
	var hs uintptr
	hr, _, _ := procWinCreateString.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)), uintptr(unsafe.Pointer(&hs)))
	if hr != 0 {
		return 0, fmt.Errorf("WindowsCreateString: %#x", hr)
	}
	return hs, nil
}

// configureWGCSession disables cursor capture (matching PrintWindow) and, on
// Windows 11+, the yellow capture border. Missing interfaces on older builds
// are ignored so capture proceeds normally.
func configureWGCSession(sess uiaObj) {
	var sess2 uiaObj
	if callUIA(sess, slotQueryInterface, uintptr(unsafe.Pointer(&iidCaptureSession2)), uintptr(unsafe.Pointer(&sess2))) == 0 && sess2 != nil {
		callUIA(sess2, slotCaptureSession2PutCursor, 0)
		releaseUIA(sess2)
	}
	var sess3 uiaObj
	if callUIA(sess, slotQueryInterface, uintptr(unsafe.Pointer(&iidCaptureSession3)), uintptr(unsafe.Pointer(&sess3))) == 0 && sess3 != nil {
		callUIA(sess3, slotCaptureSession3PutBorder, 0)
		releaseUIA(sess3)
	}
}

// wgcDevice owns one shared D3D11/WinRT graphics device and its reusable CPU
// readback staging texture. Creating the device takes ~330-550ms on Windows, so
// it stays cached across backend closes until ReleaseIdle or a real GPU loss.
type wgcDevice struct {
	mu         sync.Mutex // serializes immediate context (ctx) and staging texture
	dev        uiaObj
	ctx        uiaObj
	dxgiDev    uiaObj
	rtDev      uiaObj
	staging    uiaObj
	stagingW   uint32
	stagingH   uint32
	stagingFmt uint32

	// Protected by sharedWGCMu.
	refs    int
	retired bool
}

var (
	sharedWGCMu  sync.Mutex
	sharedWGCDev *wgcDevice
)

func newWGCDevice() (*wgcDevice, error) {
	if procRoGetActivationFactory.Find() != nil || procCreateDirect3D11DeviceFromDXGIDevice.Find() != nil {
		return nil, fmt.Errorf("WGC unavailable on this Windows build")
	}
	procRoInitialize.Call(roInitMultithreaded)

	d := &wgcDevice{}
	ok := false
	defer func() {
		if !ok {
			d.destroy()
		}
	}()

	hr, _, _ := procD3D11CreateDevice.Call(0, d3dDriverTypeHardware, 0, d3dCreateDeviceBGRA, 0, 0, 7, uintptr(unsafe.Pointer(&d.dev)), 0, uintptr(unsafe.Pointer(&d.ctx)))
	if hr != 0 || d.dev == nil || d.ctx == nil {
		return nil, fmt.Errorf("D3D11CreateDevice: %#x", hr)
	}
	if callUIA(d.dev, slotQueryInterface, uintptr(unsafe.Pointer(&iidDXGIDevice)), uintptr(unsafe.Pointer(&d.dxgiDev))) != 0 || d.dxgiDev == nil {
		return nil, fmt.Errorf("QueryInterface(IDXGIDevice) failed")
	}
	hr, _, _ = procCreateDirect3D11DeviceFromDXGIDevice.Call(uintptr(unsafe.Pointer(d.dxgiDev)), uintptr(unsafe.Pointer(&d.rtDev)))
	if hr != 0 || d.rtDev == nil {
		return nil, fmt.Errorf("CreateDirect3D11DeviceFromDXGIDevice: %#x", hr)
	}
	ok = true
	return d, nil
}

func (d *wgcDevice) isRemovedLocked() bool {
	if d == nil || d.dev == nil {
		return true
	}
	return callUIA(d.dev, slotD3D11DeviceGetRemovedReason) != 0
}

func (d *wgcDevice) isRemoved() bool {
	if d == nil {
		return true
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.isRemovedLocked()
}

func (d *wgcDevice) destroy() {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	releaseUIA(d.staging)
	releaseUIA(d.rtDev)
	releaseUIA(d.dxgiDev)
	releaseUIA(d.ctx)
	releaseUIA(d.dev)
	d.staging, d.rtDev, d.dxgiDev, d.ctx, d.dev = nil, nil, nil, nil, nil
	d.stagingW, d.stagingH, d.stagingFmt = 0, 0, 0
}

func acquireSharedWGCDevice() (d *wgcDevice, reused bool, err error) {
	sharedWGCMu.Lock()
	defer sharedWGCMu.Unlock()
	if sharedWGCDev != nil {
		sharedWGCDev.refs++
		return sharedWGCDev, true, nil
	}
	d, err = newWGCDevice()
	if err != nil {
		return nil, false, err
	}
	d.refs = 1
	sharedWGCDev = d
	return d, false, nil
}

func releaseWGCDeviceRef(d *wgcDevice) {
	if d == nil {
		return
	}
	var toDestroy *wgcDevice
	sharedWGCMu.Lock()
	d.refs--
	if d.refs <= 0 && d.retired {
		toDestroy = d
	}
	sharedWGCMu.Unlock()
	if toDestroy != nil {
		toDestroy.destroy()
	}
}

func invalidateSharedWGCDevice(d *wgcDevice) {
	if d == nil {
		return
	}
	var toDestroy *wgcDevice
	sharedWGCMu.Lock()
	if sharedWGCDev == d {
		sharedWGCDev = nil
	}
	d.retired = true
	if d.refs <= 0 {
		toDestroy = d
	}
	sharedWGCMu.Unlock()
	if toDestroy != nil {
		toDestroy.destroy()
	}
}

func releaseSharedWGCDevice() {
	var toDestroy *wgcDevice
	sharedWGCMu.Lock()
	if sharedWGCDev != nil {
		d := sharedWGCDev
		sharedWGCDev = nil
		d.retired = true
		if d.refs <= 0 {
			toDestroy = d
		}
	}
	sharedWGCMu.Unlock()
	if toDestroy != nil {
		toDestroy.destroy()
	}
}

func (d *wgcDevice) readFrame(frame uiaObj) (img *image.RGBA, devLost bool, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.dev == nil || d.ctx == nil {
		return nil, true, fmt.Errorf("WGC device closed")
	}

	var surf uiaObj
	if hr := callUIA(frame, slotCaptureFrameGetSurface, uintptr(unsafe.Pointer(&surf))); hr != 0 || surf == nil {
		return nil, isDXGIDeviceLostHR(hr) || d.isRemovedLocked(), fmt.Errorf("frame.Surface failed: %#x", hr)
	}
	defer releaseUIA(surf)

	var access uiaObj
	if hr := callUIA(surf, slotQueryInterface, uintptr(unsafe.Pointer(&iidDXGIInterfaceAccess)), uintptr(unsafe.Pointer(&access))); hr != 0 || access == nil {
		return nil, isDXGIDeviceLostHR(hr) || d.isRemovedLocked(), fmt.Errorf("QueryInterface(IDirect3DDxgiInterfaceAccess) failed: %#x", hr)
	}
	defer releaseUIA(access)

	var srcTex uiaObj
	if hr := callUIA(access, slotDXGIAccessGetInterface, uintptr(unsafe.Pointer(&iidD3D11Texture2D)), uintptr(unsafe.Pointer(&srcTex))); hr != 0 || srcTex == nil {
		return nil, isDXGIDeviceLostHR(hr) || d.isRemovedLocked(), fmt.Errorf("GetInterface(ID3D11Texture2D) failed: %#x", hr)
	}
	defer releaseUIA(srcTex)

	var desc d3d11Texture2DDesc
	callUIA(srcTex, slotD3D11Tex2DGetDesc, uintptr(unsafe.Pointer(&desc)))
	if desc.Width == 0 || desc.Height == 0 || uint64(desc.Width)*uint64(desc.Height) > 64<<20 {
		return nil, false, fmt.Errorf("invalid WGC texture size %dx%d", desc.Width, desc.Height)
	}

	if d.staging == nil || d.stagingW != desc.Width || d.stagingH != desc.Height || d.stagingFmt != desc.Format {
		releaseUIA(d.staging)
		d.staging = nil
		d.stagingW, d.stagingH, d.stagingFmt = 0, 0, 0

		stagingDesc := desc
		stagingDesc.Usage = d3d11UsageStaging
		stagingDesc.BindFlags = 0
		stagingDesc.CPUAccessFlags = d3d11CPUAccessRead
		stagingDesc.MiscFlags = 0

		var staging uiaObj
		if hr := callUIA(d.dev, slotD3D11DeviceCreateTexture2D, uintptr(unsafe.Pointer(&stagingDesc)), 0, uintptr(unsafe.Pointer(&staging))); hr != 0 || staging == nil {
			return nil, isDXGIDeviceLostHR(hr) || d.isRemovedLocked(), fmt.Errorf("CreateTexture2D(staging) failed: %#x", hr)
		}
		d.staging = staging
		d.stagingW, d.stagingH, d.stagingFmt = desc.Width, desc.Height, desc.Format
	}

	callUIA(d.ctx, slotD3D11CtxCopyResource, uintptr(unsafe.Pointer(d.staging)), uintptr(unsafe.Pointer(srcTex)))

	var mapped d3d11MappedSubresource
	if hr := callUIA(d.ctx, slotD3D11CtxMap, uintptr(unsafe.Pointer(d.staging)), 0, d3d11MapRead, 0, uintptr(unsafe.Pointer(&mapped))); hr != 0 || mapped.Data == nil {
		return nil, isDXGIDeviceLostHR(hr) || d.isRemovedLocked(), fmt.Errorf("ID3D11DeviceContext::Map failed: %#x", hr)
	}
	defer callUIA(d.ctx, slotD3D11CtxUnmap, uintptr(unsafe.Pointer(d.staging)), 0)

	w, ht := int(desc.Width), int(desc.Height)
	pitch := int(mapped.RowPitch)
	if pitch < w*4 {
		return nil, false, fmt.Errorf("unexpected row pitch %d for width %d", pitch, w)
	}
	raw := unsafe.Slice((*byte)(mapped.Data), pitch*ht)
	img = image.NewRGBA(image.Rect(0, 0, w, ht))
	for y := 0; y < ht; y++ {
		srcRow := raw[y*pitch : y*pitch+w*4]
		dstRow := img.Pix[y*img.Stride : y*img.Stride+w*4]
		for x := 0; x < w*4; x += 4 {
			dstRow[x] = srcRow[x+2]
			dstRow[x+1] = srcRow[x+1]
			dstRow[x+2] = srcRow[x]
			dstRow[x+3] = 255
		}
	}
	return img, false, nil
}

// wgcWindowSession holds one window's WGC frame pool and capture session on a
// shared wgcDevice, with a lightweight background drainer that keeps only the
// newest unread frame handle so warm preview reads stay <= 16ms old without
// stalling DWM's 2-slot buffer pool.
type wgcWindowSession struct {
	hwnd windows.HWND
	w, h int32
	dev  *wgcDevice
	item uiaObj
	pool uiaObj
	sess uiaObj

	mu         sync.Mutex
	pending    uiaObj
	poolState  wgcPoolTracker
	drainErrHR uintptr
	last       *image.RGBA
	openedAt   time.Time
	lastGrabAt time.Time
	closed     bool

	stopCh         chan struct{}
	doneCh         chan struct{}
	started        bool
	releaseDevOnce sync.Once
	closeOnce      sync.Once
}

func openWGCWindowSession(h windows.HWND, dev *wgcDevice) (*wgcWindowSession, *image.RGBA, bool, error) {
	procRoInitialize.Call(roInitMultithreaded)

	sharedWGCMu.Lock()
	dev.refs++
	sharedWGCMu.Unlock()

	s := &wgcWindowSession{
		hwnd:   h,
		dev:    dev,
		stopCh: make(chan struct{}),
		doneCh: make(chan struct{}),
	}
	ok := false
	defer func() {
		if !ok {
			s.Close()
		}
	}()

	itemName, err := makeHString("Windows.Graphics.Capture.GraphicsCaptureItem")
	if err != nil {
		return nil, nil, false, err
	}
	defer procWinDeleteString.Call(itemName)

	var interop uiaObj
	hr, _, _ := procRoGetActivationFactory.Call(itemName, uintptr(unsafe.Pointer(&iidGraphicsCaptureItemInterop)), uintptr(unsafe.Pointer(&interop)))
	if hr != 0 || interop == nil {
		return nil, nil, false, fmt.Errorf("RoGetActivationFactory(GraphicsCaptureItem): %#x", hr)
	}
	defer releaseUIA(interop)

	if hr := callUIA(interop, slotInteropCreateForWindow, uintptr(h), uintptr(unsafe.Pointer(&iidGraphicsCaptureItem)), uintptr(unsafe.Pointer(&s.item))); hr != 0 || s.item == nil {
		return nil, nil, false, fmt.Errorf("CreateForWindow failed: %#x", hr)
	}
	var sz wgcSizeInt32
	if hr := callUIA(s.item, slotCaptureItemGetSize, uintptr(unsafe.Pointer(&sz))); hr != 0 || sz.W < 1 || sz.H < 1 || int64(sz.W)*int64(sz.H) > 64<<20 {
		return nil, nil, false, fmt.Errorf("invalid WGC item size %dx%d (%#x)", sz.W, sz.H, hr)
	}
	s.w, s.h = sz.W, sz.H

	poolName, err := makeHString("Windows.Graphics.Capture.Direct3D11CaptureFramePool")
	if err != nil {
		return nil, nil, false, err
	}
	defer procWinDeleteString.Call(poolName)

	var poolStatics uiaObj
	hr, _, _ = procRoGetActivationFactory.Call(poolName, uintptr(unsafe.Pointer(&iidCaptureFramePoolStatics2)), uintptr(unsafe.Pointer(&poolStatics)))
	if hr != 0 || poolStatics == nil {
		return nil, nil, false, fmt.Errorf("RoGetActivationFactory(FramePoolStatics2): %#x", hr)
	}
	defer releaseUIA(poolStatics)

	packedSize := uintptr(uint32(sz.W)) | uintptr(uint32(sz.H))<<32
	if hr := callUIA(poolStatics, slotFramePoolCreateFreeThreaded, uintptr(unsafe.Pointer(dev.rtDev)), dxgiFormatB8G8R8A8Unorm, 2, packedSize, uintptr(unsafe.Pointer(&s.pool))); hr != 0 || s.pool == nil {
		return nil, nil, isDXGIDeviceLostHR(hr) || dev.isRemoved(), fmt.Errorf("CreateFreeThreaded failed: %#x", hr)
	}
	if hr := callUIA(s.pool, slotFramePoolCreateSession, uintptr(unsafe.Pointer(s.item)), uintptr(unsafe.Pointer(&s.sess))); hr != 0 || s.sess == nil {
		return nil, nil, isDXGIDeviceLostHR(hr) || dev.isRemoved(), fmt.Errorf("CreateCaptureSession failed: %#x", hr)
	}
	configureWGCSession(s.sess)
	s.openedAt = time.Now()
	if hr := callUIA(s.sess, slotCaptureSessionStart); hr != 0 {
		return nil, nil, isDXGIDeviceLostHR(hr) || dev.isRemoved(), fmt.Errorf("StartCapture failed: %#x", hr)
	}

	var first uiaObj
	deadline := time.Now().Add(400 * time.Millisecond)
	for time.Now().Before(deadline) {
		if callUIA(s.pool, slotFramePoolTryGetNextFrame, uintptr(unsafe.Pointer(&first))) == 0 && first != nil {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if first == nil {
		return nil, nil, dev.isRemoved(), fmt.Errorf("WGC timed out waiting for frame")
	}

	// Keep only the newest queued initial frame before reading, recording if both slots filled.
	preDrained := 1
	for {
		var next uiaObj
		if callUIA(s.pool, slotFramePoolTryGetNextFrame, uintptr(unsafe.Pointer(&next))) != 0 || next == nil {
			break
		}
		closeAndRelease(first)
		first = next
		preDrained++
	}
	s.poolState.beginOpenRead(preDrained)
	img, devLost, err := dev.readFrame(first)
	// Drain before closing first so slot 1 is still counted as occupied during readFrame.
	gotDuringRead := s.drainOnceLocked()
	s.poolState.finishOpenRead(gotDuringRead)
	closeAndRelease(first)
	if err != nil {
		return nil, nil, devLost, err
	}

	s.last = img
	s.lastGrabAt = time.Now()
	s.started = true
	go s.drainLoop()
	ok = true
	return s, img, false, nil
}

func (s *wgcWindowSession) releaseSessionObjsLocked() {
	closeAndRelease(s.pending)
	s.pending = nil
	s.poolState.hasPending = false
	closeAndRelease(s.sess)
	closeAndRelease(s.pool)
	releaseUIA(s.item)
	s.sess, s.pool, s.item = nil, nil, nil
	s.last = nil
	s.closed = true
}

func (s *wgcWindowSession) drainOnceLocked() int {
	if s.closed || s.pool == nil {
		return 0
	}
	got := 0
	for {
		var next uiaObj
		hr := callUIA(s.pool, slotFramePoolTryGetNextFrame, uintptr(unsafe.Pointer(&next)))
		if hr != 0 {
			s.drainErrHR = hr
			break
		}
		if next == nil {
			break
		}
		s.drainErrHR = 0
		got++
		if s.pending != nil {
			closeAndRelease(s.pending)
		}
		s.pending = next
	}
	return got
}

func (s *wgcWindowSession) releaseDev() {
	s.releaseDevOnce.Do(func() {
		s.mu.Lock()
		d := s.dev
		s.dev = nil
		s.mu.Unlock()
		releaseWGCDeviceRef(d)
	})
}

func (s *wgcWindowSession) device() *wgcDevice {
	s.mu.Lock()
	d := s.dev
	s.mu.Unlock()
	return d
}

func (s *wgcWindowSession) drainLoop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	procRoInitialize.Call(roInitMultithreaded)
	defer close(s.doneCh)

	tk := time.NewTicker(wgcDrainInterval)
	defer tk.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-tk.C:
			s.mu.Lock()
			if s.closed {
				s.mu.Unlock()
				return
			}
			if !s.poolState.reading && time.Since(s.lastGrabAt) >= wgcSessionMaxIdle {
				s.releaseSessionObjsLocked()
				s.mu.Unlock()
				s.releaseDev()
				return
			}
			if got := s.drainOnceLocked(); got > 0 {
				s.poolState.onDrain(got)
			}
			s.mu.Unlock()
		}
	}
}

func (s *wgcWindowSession) Close() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		s.mu.Lock()
		wasStarted := s.started
		s.closed = true
		close(s.stopCh)
		s.mu.Unlock()

		if wasStarted {
			<-s.doneCh
		}

		s.mu.Lock()
		s.releaseSessionObjsLocked()
		s.mu.Unlock()

		s.releaseDev()
	})
}

func (s *wgcWindowSession) sameSize() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.item == nil {
		return false
	}
	var sz wgcSizeInt32
	return callUIA(s.item, slotCaptureItemGetSize, uintptr(unsafe.Pointer(&sz))) == 0 && sz.W == s.w && sz.H == s.h
}

// tryGrabWarm checks session freshness and pops any pending frame under a single
// lock so an idle auto-close racing with grab cannot masquerade as a GPU failure.
// Before releasing the frame handle it drains again while reading is true so a
// frame arriving during readFrame marks the 2-slot pool saturated.
func (s *wgcWindowSession) tryGrabWarm(now time.Time, notBefore time.Time, sameTarget, sameSize bool) (img *image.RGBA, reopen bool, devLost bool, err error) {
	s.mu.Lock()
	if s.closed || s.dev == nil {
		s.mu.Unlock()
		return nil, true, false, nil
	}
	idleDur := now.Sub(s.lastGrabAt)
	staleForCall := !notBefore.IsZero() && s.openedAt.Before(notBefore)
	if sameTarget && sameSize && !staleForCall && idleDur < wgcSessionMaxIdle {
		if got := s.drainOnceLocked(); got > 0 {
			s.poolState.onDrain(got)
		}
	}
	if shouldReopenWGCSession(true, sameTarget, sameSize, staleForCall, s.poolState.hasPending, s.poolState.verifyFinalOnIdle, idleDur) {
		s.mu.Unlock()
		return nil, true, false, nil
	}
	fr := s.pending
	s.pending = nil
	if fr != nil {
		wasSaturated := s.poolState.beginWarmRead()
		s.lastGrabAt = now
		dev := s.dev
		s.mu.Unlock()

		img, devLost, err = dev.readFrame(fr)

		s.mu.Lock()
		gotDuringRead := s.drainOnceLocked()
		s.poolState.finishWarmRead(wasSaturated, gotDuringRead)
		if err == nil && !s.closed {
			s.last = img
		}
		s.mu.Unlock()
		closeAndRelease(fr)

		if err != nil {
			return nil, false, devLost, err
		}
		return img, false, false, nil
	}
	drainHR := s.drainErrHR
	s.drainErrHR = 0
	dev := s.dev
	last := s.last
	s.poolState.reading = true
	s.mu.Unlock()

	devRemoved := isDXGIDeviceLostHR(drainHR) || dev.isRemoved()

	s.mu.Lock()
	s.poolState.reading = false
	closed := s.closed
	if !closed && !devRemoved && drainHR == 0 {
		s.lastGrabAt = now
	}
	s.mu.Unlock()

	if closed {
		return nil, true, false, nil
	}
	if devRemoved {
		return nil, false, true, fmt.Errorf("WGC device removed (hr=%#x)", drainHR)
	}
	if drainHR != 0 {
		return nil, true, false, nil
	}
	if last == nil {
		return nil, true, false, nil
	}
	return last, false, false, nil
}

// Keep syscall referenced on all Windows builds even if helper changes.
var _ = syscall.SyscallN
