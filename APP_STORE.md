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

port21 is a file manager. It has no account, purchase or developer server, and every feature is available without signing in to us.

Without a server you can test: Browse > + to create a text file or folder or import files, edit and save text, create and extract ZIP archives, search, sort, Favorites, Trash, dual panes, and Settings > Analyze device files and App lock.

To test remote features, tap Connect on Home and enter any SFTP, SMB, HTTPS WebDAV or S3 compatible server. SFTP shows the server fingerprint for approval on first use. Local Network permission is requested only when connecting to a server on the same network. Transfers run while the app is open.

Face ID is used only for the optional app lock. Encryption is limited to standard protocols: SSH, TLS and SMB signing.

## Risk

App Review may ask for a working server login to check remote features. If so, provide a disposable account on a throwaway server, never a personal one.

## Status on 1 January 2027

- Version 1.0.0 build 3 was built on EAS, signed and uploaded to App Store Connect.
- Listing text, categories and five screenshots each for 6.9 inch iPhone and 13 inch iPad were pushed and read back unchanged. Screenshots are unedited captures of the 1.0.0 code in the simulator by .github/workflows/store.yml, with made up sample files.
- The listing is set to release automatically after approval.
- The privacy and support addresses point at main, so PRIVACY.md and SUPPORT.md must be merged before review.
- Not submitted for review yet.
