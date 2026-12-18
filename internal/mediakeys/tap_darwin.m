//go:build darwin && cgo

#import <AppKit/AppKit.h>
#import <ApplicationServices/ApplicationServices.h>

// In tap_darwin.go. Returns whether the event is kept from the system.
extern int mixtuiMediaKey(long long data);

static CFMachPortRef port;

static CGEventRef onEvent(CGEventTapProxy proxy, CGEventType type, CGEventRef event, void *info) {
	if (type == kCGEventTapDisabledByTimeout || type == kCGEventTapDisabledByUserInput) {
		CGEventTapEnable(port, true);
		return event;
	}
	if (type != (CGEventType)NSEventTypeSystemDefined) {
		return event;
	}
	@autoreleasepool {
		NSEvent *e = [NSEvent eventWithCGEvent:event];
		const short mediaKeys = 8; // NX_SUBTYPE_AUX_CONTROL_BUTTONS
		if (e != nil && e.subtype == mediaKeys && mixtuiMediaKey(e.data1)) {
			return NULL;
		}
	}
	return event;
}

// Does not ask the user for the permission.
int mixtuiTapAllowed(void) { return AXIsProcessTrusted(); }

int mixtuiRunTap(void) {
	port = CGEventTapCreate(kCGSessionEventTap, kCGHeadInsertEventTap, kCGEventTapOptionDefault,
		CGEventMaskBit(NSEventTypeSystemDefined), onEvent, NULL);
	if (port == NULL) {
		return 0;
	}
	CFRunLoopSourceRef source = CFMachPortCreateRunLoopSource(NULL, port, 0);
	CFRunLoopAddSource(CFRunLoopGetCurrent(), source, kCFRunLoopCommonModes);
	CFRelease(source);
	CGEventTapEnable(port, true);
	CFRunLoopRun();
	return 1;
}
