//go:build darwin && cgo

#include <CoreFoundation/CoreFoundation.h>

// In watch_darwin.go.
extern void mixtuiMusicChanged(void);

static void onChange(CFNotificationCenterRef center, void *observer, CFNotificationName name,
	const void *object, CFDictionaryRef info) {
	mixtuiMusicChanged();
}

void mixtuiWatchMusic(void) {
	CFNotificationCenterAddObserver(CFNotificationCenterGetDistributedCenter(), NULL, onChange,
		CFSTR("com.apple.Music.playerInfo"), NULL, CFNotificationSuspensionBehaviorDeliverImmediately);
	// A run loop with nothing to wait for returns at once.
	CFRunLoopTimerRef never = CFRunLoopTimerCreateWithHandler(NULL, CFAbsoluteTimeGetCurrent() + 1e9, 1e9, 0, 0,
		^(CFRunLoopTimerRef t) {});
	CFRunLoopAddTimer(CFRunLoopGetMain(), never, kCFRunLoopCommonModes);
	CFRelease(never);
	CFRunLoopRun();
}

// Works even if the run loop has not started yet.
void mixtuiStopWatching(void) {
	CFRunLoopPerformBlock(CFRunLoopGetMain(), kCFRunLoopCommonModes, ^{ CFRunLoopStop(CFRunLoopGetMain()); });
	CFRunLoopWakeUp(CFRunLoopGetMain());
}
