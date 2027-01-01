# App Store submission

App Store Connect app 6855032356, bundle app.port21.mobile, version 1.0.0. store.config.json holds the listing text and screenshots. Push it with `npx eas-cli@latest metadata:push`. Uploads use `npx eas-cli@latest build -p ios --profile production --auto-submit`.

Never commit the reviewer contact details. This repository is public.

## Entered by the owner in App Store Connect

The Expo tooling cannot set these.

1. Age rating: answer No or None to every question. The app has no social media, chat, user generated content, web browser, gambling or ads.
2. App Privacy: Data Not Collected. This matches PRIVACY.md and the privacy manifest. Publish the answer.
3. Pricing and Availability: Free, and the countries wanted.
4. Content rights: the app does not show third party content.
5. EU Digital Services Act trader status, if the app is offered in the EU. This is the owner's legal declaration.
6. App Review Information: name, phone, email and the notes below. Untick "Sign-in required".
7. Build: choose the newest 1.0.0 build. Then Add for Review and Submit.

## Review notes

Used both as the reply to App Review and as the Notes field. Replace the bracketed values. Never commit the address or password.

1. SCREEN RECORDING
Attached. Recorded on [iPhone model], iOS [version], starting from app launch. The app has no account, registration, user-generated content sharing or paid features, so those flows do not exist.

2. PURPOSE AND AUDIENCE
port21 is a file manager for people who keep files on their own storage, such as a home server, NAS, office file share or S3 compatible bucket. iPhone and iPad users often need several apps to reach these and cannot tell whether a copy arrived intact. port21 puts local files and the user's servers side by side, copies in both directions, and reads every copy back to confirm it matches. Audience: home server and NAS owners, IT staff, developers and small offices.

3. HOW TO ACCESS THE MAIN FEATURES
No sign-in to port21 exists. To test server features, use this sample server, which holds sample files only:
- On Home tap Connect, then WebDAV
- Label: Sample
- Host: [address]
- Username: [user]
- Password: [password]
- Tap Connect. Sample files appear.
Download: tap the ... button beside README.txt, then Download offline. Transfers shows Verified.
Upload: in Browse tap Dual, tap ... beside a file in On My Device, then Copy to other pane.
Edit: tap ... beside README.txt on the server, then Edit as text, change it, tap Save, then Save with backup. The original stays beside it as a backup.
Without a server: in Browse choose On My Device and tap + to create a text file or folder. Tap ... on a file for Create ZIP and Move to Trash. Settings has Analyze device files and the optional App lock (Face ID, Touch ID or passcode).
Transfers run while the app is open. The sample server accepts files up to 10 MB.

4. EXTERNAL SERVICES
None are required. The app connects directly to the server the user enters, using SFTP, SMB, WebDAV over HTTPS or the S3 protocol. There is no developer backend, analytics, advertising, AI, payment or authentication service. The privacy policy, help and license links open pages on GitHub.

5. REGIONAL DIFFERENCES
None. The app works the same in all regions.

6. REGULATED INDUSTRY OR PROTECTED MATERIAL
Not applicable. The app is a general utility and includes no protected third-party content. Open source components are listed under Settings > Licenses.

7. IN-APP PURCHASE
None. The app is free and every feature is included.

## Reviewer server

Give App Review only a disposable account on a throwaway server, never a personal one.

## Status on 1 January 2027

- Version 1.0.0 build 3 was built on EAS, signed and uploaded to App Store Connect.
- Listing text, categories and five screenshots each for 6.9 inch iPhone and 13 inch iPad were pushed and read back unchanged. Screenshots are unedited captures of the 1.0.0 code in the simulator by .github/workflows/store.yml, with made up sample files.
- The listing is set to release automatically after approval.
- The privacy and support addresses point at main, so PRIVACY.md and SUPPORT.md must be merged before review.
- Submitted by the owner. Apple answered with Guideline 2.1, Information Needed: a recording from a physical device and written answers, no defect reported. The review notes had been empty.
- review-server/ is a throwaway WebDAV server with sample files for the reviewer. It passes TestRealDAV locally. Delete the deployed copy after approval.
