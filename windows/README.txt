Phone Mic for Windows 10 and 11 • x64

1. Install the standard VB-CABLE from https://vb-audio.com/Cable/ and restart
   Windows. The driver requires an administrator and is distributed separately.
   Without it, Phone Mic can display the incoming level only.
2. Check the archive against SHA256SUMS from the release. Extract the entire
   folder and open PhoneMic.exe as your normal user. The executable has no
   Authenticode signature.
3. Choose the LAN shared with your phone. To change networks, stop receiving,
   switch adapters, then start again. Allow firewall access only on a trusted
   private network. Keep TCP port 47831 off the public internet.
4. Scan the QR on the PC using Safari or Chrome on your phone. Alternatively,
   open the HTTPS address shown and enter its eight-digit PIN. Keep the QR,
   PIN and pairing URL private. If asked to trust a certificate, open
   Certificates on the PC and compare the address and SHA-256 fingerprints.
   Transfer only the public .cer to your own phone. Never share identity.pem.
   Adding a CA changes the phone's trust settings. Stop if you cannot verify
   it and remove that trust after use.
5. To send to multiple computers, add up to two more addresses and their PINs
   before streaming. Each certificate must be trusted by the phone. Tap Start
   streaming, allow the microphone, and keep the page visible. Tap again to mute.
6. Select CABLE Output (VB-Audio Virtual Cable) as the recording device in the
   browser, call or recording app. Phone Mic sends audio to CABLE Input.
   Check both the default playback device and the default communications
   device in Windows Sound settings. Select your speakers or headphones
   for both to keep call audio out of the mic. Leave monitoring off.
   If the meter is moving but the app is silent, check its microphone
   permission. Both cable endpoints must be enabled and use the original names.
7. Stop on the phone when finished. Reset PIN to revoke the pairing link or
   close the PC window to stop receiving. The receiver does not save audio,
   set itself to start at login, or change the system default devices.

To remove, close Phone Mic and delete the extracted folder. After removing
the matching certificate trust on the phone, you can remove the files in
%LOCALAPPDATA%\Phone Mic\TLS. Use the vendor's installer to manage VB-CABLE.

Updates
Keep the entire PhoneMic folder including VERSION in a writable local
directory. The receiver checks GitHub at startup and every 24 hours. End
the stream and choose Update to … to verify and install the new version.
Leave the reopened app running for a few seconds to clear the previous
files. Scan again. VB-CABLE, shortcuts and certificates stay in place.
A startup failure triggers a rollback attempt. Set PHONE_MIC_NO_UPDATE_CHECK=1
at launch to disable background checks.
