# Demo recordings

Videos and screenshots of the MIRA demo store and the admin dashboard, recorded from real runs so that the demo can be
shown without waiting. Every popup in them was chosen live by MIRA's API.

## Videos

| Video | Length | What happens |
|---|---|---|
| [00-full-demo.mp4](videos/00-full-demo.mp4) | 3:22 | All five clips below, each with a title card |
| [01-coupon-checkout-chat.mp4](videos/01-coupon-checkout-chat.mp4) | 0:42 | A shopper adds Wireless Bluetooth Earbuds (₹1,999) to the cart and MIRA offers a one-time 5 % coupon (high risk, 0.73). The coupon takes ₹99 off at checkout. When the shopper moves to leave the checkout, MIRA opens the store's own help chat, which answers a question about returns. The order is placed with the coupon. |
| [02-save-cart-and-emails.mp4](videos/02-save-cart-and-emails.mp4) | 0:45 | A shopper adds a ₹599 water bottle and MIRA offers to save the cart (high risk, 0.74). The shopper saves it with an email address and closes the tab. The saved-cart email arrives at once; about 2 minutes later MIRA closes the visit as abandoned and the store sends one reminder. |
| [03-free-shipping-add-on.mp4](videos/03-free-shipping-add-on.mp4) | 0:41 | Three offers in one visit: save the cart (closed with ×), then "Shop with confidence" and "You are ₹400 away from free shipping", each time the shopper moves to leave. One click adds a ₹499 book and the ₹1,098 order ships free. |
| [04-browsing-compare.mp4](videos/04-browsing-compare.mp4) | 0:19 | A shopper with an empty cart looks at two products. MIRA offers to compare them (high risk, 0.91) and the comparison page opens. |
| [05-admin-dashboard.mp4](videos/05-admin-dashboard.mp4) | 0:38 | The admin dashboard: the overview, the list of visits, and the first shopper's visit with its risk over time, its events and both decisions (action, reason, risk score, how it was chosen and what the shopper did), then the demo mode setting. |

The videos are H.264 MP4 files at 1920 × 1080 that play in any video player or slide deck. To watch one, download it
from its GitHub page.

## Screenshots

<table>
<tr>
<td width="50%"><img src="screenshots/01-coupon-popup.png" alt="Coupon popup"><br>1. A one-time 5 % coupon after a ₹1,999 item is added</td>
<td width="50%"><img src="screenshots/02-checkout-with-coupon.png" alt="Checkout with the coupon"><br>2. The coupon takes ₹99 off at checkout</td>
</tr>
<tr>
<td><img src="screenshots/03-help-chat-opens.png" alt="Help chat opens"><br>3. Moving to leave the checkout opens the store's help chat</td>
<td><img src="screenshots/04-help-chat-answer.png" alt="Help chat answer"><br>4. The chat answers from the store's real policies</td>
</tr>
<tr>
<td><img src="screenshots/05-order-confirmation.png" alt="Order confirmation"><br>5. The order confirmation lists the coupon</td>
<td><img src="screenshots/06-save-cart-popup.png" alt="Save cart popup"><br>6. An offer to save a ₹599 cart</td>
</tr>
<tr>
<td><img src="screenshots/07-cart-saved.png" alt="Cart saved"><br>7. The cart is saved for 7 days, with a restore link</td>
<td><img src="screenshots/08-saved-cart-email.png" alt="Saved cart email"><br>8. The saved-cart email in Mailpit</td>
</tr>
<tr>
<td><img src="screenshots/09-reminder-email.png" alt="Reminder email"><br>9. One reminder after the visit is closed as abandoned</td>
<td><img src="screenshots/10-trust-popup.png" alt="Trust popup"><br>10. "Shop with confidence" when the shopper moves to leave</td>
</tr>
<tr>
<td><img src="screenshots/11-free-shipping-popup.png" alt="Free shipping popup"><br>11. ₹400 away from free shipping, with cheap add-ons</td>
<td><img src="screenshots/12-cart-ships-free.png" alt="Cart ships free"><br>12. One add-on later the order ships free</td>
</tr>
<tr>
<td><img src="screenshots/13-compare-popup.png" alt="Compare popup"><br>13. Browsing two products: an offer to compare them</td>
<td><img src="screenshots/14-compare-page.png" alt="Compare page"><br>14. The two products side by side</td>
</tr>
<tr>
<td><img src="screenshots/15-admin-overview.png" alt="Admin overview"><br>15. Admin overview: risk scores, results per intervention, system metrics</td>
<td><img src="screenshots/16-admin-session-decisions.png" alt="Session decisions"><br>16. One visit's events and decisions, with the reason and risk score</td>
</tr>
<tr>
<td><img src="screenshots/17-admin-settings-demo-mode.png" alt="Demo mode setting"><br>17. Settings: demo mode and how MIRA chooses</td>
<td></td>
</tr>
</table>

## How they were made

- Recorded on 11 Dec 2026 from the Docker Compose stack at commit `5c7fa3a`, in headless Chromium driven by Playwright,
  with demo mode on and fixed rules (Admin → Settings → How MIRA chooses).
- Nothing is staged: the store, the API, the model and the webhooks ran as usual, and each popup is the one the API
  returned. Captions that start with MIRA come from the API's own decision log: the action, the reason, what triggered
  it and the risk score.
- Waiting is cut and marked with a "… later" card. In demo mode MIRA leaves at least 20 seconds between offers, and the
  reminder email comes about 2 minutes after the tab is closed.
- The mouse pointer, the address bar and the captions were drawn onto the recording afterwards.
- Emails go to example.com addresses and are caught by Mailpit. Payments are simulated.
- Demo mode is meant for live demos only: lower risk bands (0.30 / 0.45 / 0.60), at most 3 offers per visit, at least
  20 seconds apart, and no holdout group.
