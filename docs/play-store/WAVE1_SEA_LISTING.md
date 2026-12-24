# Google Play Console — Wave 1 International Launch Pack (SG, MY, TH + Global English)

> **Target Countries (Wave 1):** Singapore (SG), Malaysia (MY), Thailand (TH) + English (`en-US`) Store Listing.
>
> **24 December 2026:** AAB `1.51.0 (85)` passed the owner's Internal testing. Publishing overview shows three changes in review: the Production full rollout, the addition of Malaysia, Singapore, and Thailand alongside Indonesia, and an English (`en-US`) translation of the main store listing. Indonesian remains the default language. Managed publishing is on. After approval, the owner must select **Publish changes** and verify availability in the new markets.
> **Language Support in App:** Bahasa Indonesia (`id`) & English (`en`), auto-detected from device locale (`system` mode) with manual switcher in **Settings → Language**.

---

## 1. Store Listing (`en-US`) — Ready to Copy-Paste

### App Name (≤ 30 characters)
- **Text:** `WuzzChat` *(8 characters)*

### Short Description (≤ 80 characters)
- **Text:** `Private E2EE 1-on-1 chat, moderated groups, voice calls, and community feed.` *(76 characters)*

### Full Description (≤ 4,000 characters)
```text
WuzzChat is a fast, modern messaging and community app built for private conversations, organized groups, and real-time voice communication.

PRIVATE 1-ON-1 MESSAGING (E2EE)
• End-to-end encrypted (E2EE) direct messages where private keys stay on your device.
• Transfer encryption keys securely between your devices using QR code transfer.
• Send text, photos, videos, voice notes, and documents with delivery and read receipts.

ORGANIZED GROUPS & FORUM TOPICS
• Create public or private groups with invite links and optional admin approval.
• Break big discussions into focused Forum Topics without cluttering the main chat.
• Full group moderation tools for Creators and Admins: announcement mode, slow mode, media/link permissions, member mute (timed or permanent), and admin message moderation.

VOICE CALLS & GROUP LIVE STREAMING
• Crystal-clear 1-on-1 voice calls with background audio support.
• Host or join ephemeral Group Live Streams with real-time interaction.

COMMUNITY FEED & DAILY PUZZLE
• Share updates and multi-photo posts in the Community Feed.
• Challenge your friends and groups in Wuzz Grid, a daily logic puzzle game with optional leaderboards.

BUILT FOR PRIVACY & SAFETY
• No ads and no behavioral ad tracking.
• Built-in reporting and blocking tools for messages, posts, comments, groups, and users.
• Optional Google Sign-In and in-app account deletion anytime.
```
*(~1,365 characters — well within Google Play's 4,000-character limit.)*

### Recommended Screenshot Captions (English, 6 Slides)
1. **Private E2EE 1-on-1 Chats** — *Your keys stay on your device.*
2. **Organized Group Chats & Moderation** — *Slow mode, permissions, and member controls.*
3. **Focused Forum Topics** — *Keep every discussion structured and easy to follow.*
4. **Community Feed** — *Share updates and multi-photo stories with your community.*
5. **1-on-1 Voice Calls & Group Live** — *Connect in real time whenever it matters.*
6. **Daily Wuzz Grid Puzzle** — *Compete with friends and groups every day.*

---

## 2. Public Legal URLs (English — Static Routes on `chat.wuzzhub.id`)

| Document | Indonesian (Existing) | English (New — Wave 1) |
| :--- | :--- | :--- |
| **Privacy Policy** | `https://chat.wuzzhub.id/privacy` | `https://chat.wuzzhub.id/en/privacy` |
| **Terms of Service** | `https://chat.wuzzhub.id/terms` | `https://chat.wuzzhub.id/en/terms` |
| **Child Safety Standards** | `https://chat.wuzzhub.id/child-safety` | `https://chat.wuzzhub.id/en/child-safety` |
| **Delete Account** | `https://chat.wuzzhub.id/delete-account` | `https://chat.wuzzhub.id/en/delete-account` |

> Every legal page includes an `ID | EN` language switcher at the top right.

---

## 3. Google Play Console Pre-Launch Checklist (SG, MY, TH)

### A. Countries & Regions
- [x] Submit the addition of Singapore (`SG`), Malaysia (`MY`), and Thailand (`TH`) under **Production → Countries/regions**.
- [x] Submit the `en-US` store listing translation and keep Indonesian as the default.
- [ ] Publish the approved changes and verify the Production release and store listing in the three new markets.

### B. Legal & Policy Compliance
- [ ] **Privacy Policy URL:** Verify `https://chat.wuzzhub.id/en/privacy` is reachable (HTTP 200) and linked in Store Settings.
- [ ] **Child Safety Standards:** Verify `https://chat.wuzzhub.id/en/child-safety` is linked in Play Console App Content → Child Safety Standards.
- [ ] **Account Deletion URL:** Verify `https://chat.wuzzhub.id/en/delete-account` is linked in Data Safety → Account Deletion.
- [ ] **Age Rating / IARC:** Re-verify IARC questionnaire reflects UGC (chat, groups, community feed, reporting & blocking) and minimum age 13+ (or local minimum age).

### C. Data Safety Form Verification
Confirm all active SDKs & data flows match `/en/privacy`:
- [ ] **Google Sign-In:** Email & Google Account ID (Account Management).
- [ ] **Firebase Cloud Messaging (FCM):** Device/push tokens (App Functionality).
- [ ] **Firebase Crashlytics:** Crash logs & diagnostics (App Functionality — no message contents).
- [ ] **Google ML Kit (QR Scanner):** On-device scanning + Google SDK diagnostics.
- [ ] **Google Play Billing (`expo-iap`):** Purchase history & order verification (Stars).
- [ ] **LiveKit:** Ephemeral live audio/video relay (not recorded/stored).
- [ ] **No ads / no ad trackers / no data selling.**

### D. Monetization, Taxes & Local Currency Pricing (`star_*` IAP)
- [x] Save prices and availability for all three regional markets under **Monetize with Play → Products → One-time products → Purchase option `buy`**. Use Google Play's bulk conversion from the existing Indonesian price for each package.

| Product | Indonesia (IDR) | Malaysia (MYR) | Singapore (SGD) | Thailand (THB) |
| --- | ---: | ---: | ---: | ---: |
| `star_50` | 5,000 | 0.99 | 0.48 | 10.00 |
| `star_100` | 10,000 | 2.49 | 0.98 | 20.00 |
| `star_500` | 50,000 | 11.99 | 3.98 | 99.00 |

For a price-only update, edit each existing purchase option in Play Console. A new AAB is unnecessary. Bulk conversion runs once, so repeat it for selected markets if their prices should follow a later IDR change. The app displays Google's localized `displayPrice` via `starBilling.ts`. [Google Play one-time products](https://support.google.com/googleplay/android-developer/answer/16430488?hl=en)

- [ ] Verify regional Star purchase availability and displayed prices after the Production rollout.
- [ ] **Payments Profile & Tax Info:** Confirm tax compliance settings in Google Play Console for digital goods GST (SG), SST (MY), and VAT (TH) — Google Play acts as Merchant of Record for consumer digital taxes in these regions where applicable.

### E. App Access (Play Review Team)
- [ ] Provide active English-ready demo reviewer credentials (username + password via *"Sign in with username"* link on the Login screen) in **App Content → App Access**.
