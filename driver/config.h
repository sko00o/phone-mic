// Phone Mic: only the microphone is visible. The receiver opens the hidden
// playback device by its Core Audio UID. Both devices use the same clock.
#define kDriver_Name "PhoneMic"
#define kDevice_Name "Phone Mic"
#define kDevice2_Name "Phone Mic Bridge"
#define kHas_Driver_Name_Format 0
#define kPlugIn_BundleID "local.phonemic.hal"
#define kPlugIn_Icon "PhoneMic.icns"
#define kManufacturer_Name "Phone Mic"
#define kNumber_Of_Channels 2
#define kDevice_HasOutput 0
#define kDevice2_HasInput 0
#define kDevice2_IsHidden 1
#define kCanBeDefaultDevice (inObjectID == kObjectID_Device && inAddress->mScope != kAudioObjectPropertyScopeOutput)
#define kCanBeDefaultSystemDevice 0
#define kSampleRates 48000
