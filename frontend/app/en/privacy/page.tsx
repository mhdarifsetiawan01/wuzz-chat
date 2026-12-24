import type { Metadata } from 'next'
import LegalPage from '../../_legal/LegalPage'
import { SUPPORT_EMAIL } from '@/lib/legal'

export const metadata: Metadata = {
  title: 'Privacy Policy — Wuzz Chat',
  description: 'What data Wuzz Chat collects, how it is used, and how to delete it.',
}

export default function PrivacyPageEn() {
  return (
    <LegalPage title="Privacy Policy" slug="privacy" lang="en">
      <p>
        This policy explains what data the Wuzz Chat app and service (&ldquo;we&rdquo;, &ldquo;us&rdquo;) process, why
        it is used, and the choices you have. By creating an account, you agree to this policy.
      </p>

      <h2>1. Data we collect</h2>
      <ul>
        <li><strong>Account:</strong> username, display name, password (stored as a bcrypt hash, never in plain text), profile photo, bio, and status message that you provide.</li>
        <li><strong>Direct messages (1-on-1):</strong> end-to-end encrypted (E2EE). Our servers only store ciphertext; private keys stay on your device and cannot be read by us.</li>
        <li><strong>Group messages, forum topics, and community Feed:</strong> stored on our servers in readable form so they can be delivered to members, searched, and moderated. Do not share secrets in these spaces.</li>
        <li><strong>Media files in messages</strong> (photos, voice notes, documents): stored temporarily on server storage and automatically deleted within 1 day after being sent. <strong>Profile photos and Feed post media</strong> are stored while your account is active.</li>
        <li><strong>Devices and sessions:</strong> device ID, device name and platform, user agent, IP address, last active timestamp, and push notification token (Firebase Cloud Messaging).</li>
        <li><strong>Social graph:</strong> friends list, friend requests, and blocked users.</li>
        <li><strong>Wuzz Grid daily game:</strong> for each puzzle you play, we store the puzzle date, start and completion times, duration, wrong answer count, and status; consecutive day streak along with your best record and streak freezes; and your settings (device timezone, public leaderboard opt-in, hiding results from friends and groups, and reminder preference). Timezone is used only to determine daily puzzle rollover; we do not collect your location.</li>
        <li><strong>Leaderboards:</strong> your completion time is visible to your friends and fellow group members, together with your display name and profile photo, unless a block exists between you and that person. You can hide your results from friend and group boards using &ldquo;Hide my results from friends and groups&rdquo; below the leaderboard (shown by default; your streak is unaffected). <strong>The public leaderboard is optional and off by default.</strong> If you turn it on, any app user can see your @username and time (display name and profile photo are not shown). You can turn it off anytime in the app. Moderation staff may remove an account from the public board and record the reason.</li>
        <li><strong>Crash reports:</strong> when the app crashes, technical data is sent automatically to Google Firebase Crashlytics: device type and model, Android and app versions, stack traces, and a random account ID. No message contents, usernames, or passwords are included.</li>
        <li><strong>Sign in with Google:</strong> when you sign in or link a Google account, we store your Google account identifier (unique ID) and Google email address solely to recognize your account at sign-in and show which Google account is linked. We do not read your contacts, Drive, or other Google data, and we do not store your Google name or photo.</li>
        <li><strong>Reports and moderation:</strong> if you report content or a user, we store the report along with the description and evidence you submit. Our moderation team records actions taken (such as content removal or account suspension) together with the timestamp and reason.</li>
        <li><strong>Stars and paid groups</strong> (where available for your account): every change to your Star balance (purchases, paid group access, Live Streaming tickets and gifts, extra pause slots, refunds, cancellations, and debt repayments), along with timestamps and related groups; your Star balance and any Star debt; purchase data from Google Play (Google order number, product, Star amount, timestamp, status, purchase token, and test-purchase flag); and paid groups you have paid for. If you apply to become a Creator, we store your application, status, and review notes from our team; this application data is deleted when your account is deleted. If you are a creator partner, we also store your partnership status and the Stars received by your paid groups and Live Streams along with their settlement value. <strong>We never receive or store your card numbers, bank accounts, or payment methods</strong>; payments are processed directly by Google Play.</li>
        <li><strong>Group Live Streaming</strong> (where available for your account): we only store session metadata (title, group, Host, active/paused/ended status, active duration, peak viewer count, ticket list, Star gifts, and room moderation actions). <strong>Live video and audio streams are not recorded or stored on our servers.</strong> Live chat comments are <em>ephemeral</em> and are not saved to the group chat history.</li>
      </ul>
      <p>We currently do not show ads and do not sell data. We do not use behavioral analytics SDKs or ad trackers. We use Google Firebase Crashlytics for technical crash reporting and Google ML Kit for QR code scanning (see section 4). If we add advertising or analytics services in the future, this policy will be updated before those features launch.</p>

      <h2>2. Device permissions</h2>
      <ul>
        <li><strong>Camera:</strong> to scan QR codes (E2EE key transfer and invite links using on-device Google ML Kit), capture photos or videos you choose to send, and broadcast video when you start or join a Group Live Stream stage (supported by a foreground service with an active notification that stops immediately when the stream is paused or ended).</li>
        <li><strong>Microphone:</strong> for voice messages, 1-on-1 voice calls (supported by a foreground service so audio stays connected when the screen is off), and Group Live Stream audio.</li>
        <li><strong>Notifications:</strong> to notify you of incoming messages and calls, and, if enabled, daily Wuzz Grid reminders. Reminders are scheduled locally on your device (not sent from our servers) and can be turned off anytime.</li>
        <li><strong>Photos/files:</strong> only files you explicitly choose to send or set as your profile photo.</li>
      </ul>

      <h2>3. How we use data</h2>
      <ul>
        <li>Operating the service: authentication, delivering messages, calls, and notifications.</li>
        <li>Stability: fixing crashes and app bugs based on technical crash reports.</li>
        <li>Game and leaderboards: calculating your results and streak, displaying leaderboards according to your preferences above, and preventing cheating (completion time is calculated by the server, and impossibly fast results are excluded from leaderboards).</li>
        <li>Stars and paid groups: verifying purchases with Google Play, crediting and debiting balances, granting paid group access, handling refunds, cancellations, and disputes, preventing fraud (such as Google-refunded or revoked purchases), calculating creator partner shares, and fulfilling financial and tax record-keeping obligations.</li>
        <li>Security: enforcing device limits, revoking sessions, preventing abuse, and reviewing reports. Accounts that violate our terms may be suspended; we store the suspension date and reason, and accounts can be restored if a suspension is lifted.</li>
        <li>AI Memory feature <strong>(limited trial)</strong>: this feature is only enabled on selected trial groups and is not yet available to general users. In those groups, message text from ended or closed <strong>forum topics</strong> is sent to a third-party language model (LLM) provider (currently Groq) to generate summaries. Summaries are only published to the group archive after group admin approval, and admins can delete them anytime. E2EE direct messages are never read by AI. Outside these trial groups, no message text is sent. We will update this policy before expanding availability.</li>
      </ul>

      <h2>4. Third parties that process data</h2>
      <ul>
        <li>Google (Sign in with Google): verifies your identity when you choose to sign in with your Google account.</li>
        <li>Google Play: processes Star payments. Google receives your payment details directly under Google&rsquo;s policies; we only receive purchase status (order number, product, status, and an obfuscated WuzzChat account identifier) to verify and record it.</li>
        <li>Google Firebase Cloud Messaging: delivers push notifications (receives device tokens and notification payloads).</li>
        <li>Google Firebase Crashlytics: receives technical crash reports as described above, solely to improve app stability.</li>
        <li>Google ML Kit (QR code scanner): a Google SDK that scans on your device. This SDK sends technical data to Google for diagnostics and SDK usage analytics: device information (manufacturer, model, OS version), app package name and version, a per-installation identifier not intended to uniquely identify you, and performance metrics. According to Google&rsquo;s documentation, camera images and scanned QR code contents are not included in this data.</li>
        <li>Language model (LLM) provider for AI Memory (currently Groq): receives only message text from forum topics in groups participating in the limited trial described above. It does not receive text from other groups.</li>
        <li>Telegram: used for internal alerts to our moderation team when a new report arrives. Messages contain only the report type, reason, and a link to the moderator page; they do not contain message contents, evidence, usernames, or your personal data.</li>
        <li>Real-time media infrastructure provider for Group Live Streaming (currently LiveKit): relays <em>ephemeral</em> live audio and video streams between authorized group members and reports participant connection status to our servers; it does not record or store stream video or audio.</li>
        <li>Our database provider (currently Supabase) and media file storage provider (currently Cloudflare R2).</li>
        <li>Redis service provider used to relay transient messages between servers and not for permanent storage (currently Upstash).</li>
        <li>Server (VPS) provider hosting our backend application.</li>
      </ul>
      <p>The providers above process data only on our instructions. We may change providers, including language model providers or moving data to our own servers; this list reflects our current providers and will be updated, along with the effective date, when changes occur. We may disclose data where required by applicable law.</p>
      <p><strong>Cross-border data transfers:</strong> because our servers and the third-party infrastructure providers listed above (such as Google/Firebase, Cloudflare, Supabase, Upstash, LiveKit, and Groq) operate across multiple regions, your data may be processed and stored outside your country of residence. We apply access controls, transport encryption (HTTPS/WSS), and standard safeguards to protect your data in accordance with applicable data protection laws.</p>

      <h2>5. Retention and deletion</h2>
      <ul>
        <li>Data is retained while your account is active.</li>
        <li>You can delete your account anytime in the app: <strong>Settings → Delete Account</strong>, or via the <a href="/en/delete-account">Delete Account</a> page.</li>
        <li>When your account is deleted, we delete: your profile, password, sessions and devices, push tokens, public keys, friend relationships, group memberships, messages you sent, your posts, comments, and likes on the community Feed, and your game data (puzzle attempts, streak, settings, and public leaderboard moderation records). Your username is released and may be used by others.</li>
        <li><strong>Star transaction records are excluded from deletion.</strong> Star ledger history, Google Play purchase records, paid group access records, Star debt, and Stars received by creator partners remain stored after account deletion, linked only to an internal account ID (without name, photo, or profile), for <strong>up to 10 years</strong> to comply with statutory tax record-keeping requirements, after which they are deleted. During this period, records are used solely for legal and tax compliance, disputes or refunds, and fraud prevention. If you delete your account, any remaining Star balance is forfeited; the app displays your balance and asks for confirmation before deletion.</li>
        <li>Encrypted messages already stored on other users&rsquo; devices cannot be deleted by us. Media files awaiting automatic deletion are typically removed in less than one day. Technical disaster-recovery backups, managed by us or our infrastructure providers, follow their standard rotation cycles and are not used for any other purpose.</li>
        <li><strong>Moderation reports:</strong> reporter evidence text and notes are automatically deleted <strong>90 days after a report is closed</strong>, unless retained for referral to authorities. Moderator action logs and basic report metadata (type, reason, status, timestamp) may be retained as needed for safety and enforcement, including after a reported account is deleted.</li>
      </ul>

      <h2>6. Security</h2>
      <p>
        Connections use HTTPS/WSS, passwords are hashed, and direct messages are E2EE encrypted. Because encryption keys
        exist only on your device, <strong>if your keys are lost and you have no other linked device, older direct messages cannot be recovered</strong>
        (including by us). No system is completely secure; please report security vulnerabilities to the contact address below.
      </p>

      <h2>7. Your rights</h2>
      <p>
        You can view and edit your profile in the app, block users, delete your account, and request a copy or deletion
        of your data via the email below. We respond within a reasonable timeframe.
      </p>

      <h2>8. Children</h2>
      <p>Wuzz Chat is intended for users aged at least 13 years (or the minimum age required in your country). We do not knowingly collect data from children below this age; please contact us so we can delete the account. Appearing on the Wuzz Grid public leaderboard is opt-in (off by default) and displays only @username and completion time.</p>

      <h2>9. Policy changes</h2>
      <p>Material changes will be announced in the app or on this page, with an updated effective date.</p>

      <h2>10. Contact</h2>
      <p>Privacy questions or data requests: <a href={`mailto:${SUPPORT_EMAIL}`}>{SUPPORT_EMAIL}</a>.</p>
    </LegalPage>
  )
}
