import bisect
import json
from datetime import datetime, timedelta, timezone
from pathlib import Path

EXIT_INTENT_SHARE = 0.7
BUYER_TAB_SWITCH_SHARE = 0.1
EXIT_SIGNALS = ["pointer", "pointer", "tab_hidden"]
SEARCH_WORDS = ["shoe", "bottle", "keyboard", "python", "yoga", "lamp", "watch", "jacket", "book", "bat", "kettle", "headphones"]
PAYMENT_METHODS = ["cod", "upi", "card"]
IDLE_THRESHOLD_SECONDS = 30
REAL_GAPS_FILE = Path(__file__).with_name("real_gaps.json")


def load_real_gaps():
    return json.loads(REAL_GAPS_FILE.read_text())["quantiles"]


class Journey:
    def __init__(self, products, rng, real_gaps=None):
        self.products = products
        self.rng = rng
        self.real_gaps = real_gaps
        self.clock = datetime(2000, 1, 1, tzinfo=timezone.utc)
        self.cart = {}
        self.viewed = []
        self.events = []
        self.page = "/"

    def wait(self, low, high):
        self.clock += timedelta(seconds=self.rng.uniform(low, high))

    def think(self, low, high):
        if self.real_gaps:
            self.pause(self.real_gap(low))
        else:
            self.wait(low, high)

    def pause(self, seconds):
        if seconds > IDLE_THRESHOLD_SECONDS:
            self.clock += timedelta(seconds=IDLE_THRESHOLD_SECONDS)
            self.add("IDLE", metadata={"idle_seconds": IDLE_THRESHOLD_SECONDS})
            seconds -= IDLE_THRESHOLD_SECONDS
        self.clock += timedelta(seconds=seconds)

    def real_gap(self, minimum):
        last = len(self.real_gaps) - 1
        lowest = min(bisect.bisect_left(self.real_gaps, minimum), last - 1)
        position = self.rng.uniform(lowest, last)
        index = min(int(position), last - 1)
        low, high = self.real_gaps[index], self.real_gaps[index + 1]
        return max(minimum, low + (high - low) * (position - index))

    def add(self, event_type, product_id="", metadata=None):
        self.events.append({
            "event_type": event_type,
            "timestamp": self.clock,
            "page": self.page,
            "product_id": product_id,
            "metadata": metadata or {},
        })

    def cart_totals(self):
        items = sum(quantity for _, quantity in self.cart.values())
        value = sum(product["price"] * quantity for product, quantity in self.cart.values())
        return {"cart_items": items, "cart_value": value}

    def start(self):
        self.add("SESSION_START")
        self.visit("/")

    def visit(self, page):
        self.wait(1, 6)
        self.page = page
        self.add("PAGE_VIEW")

    def search(self):
        self.wait(3, 12)
        self.page = "/"
        self.add("SEARCH", metadata={"query": self.rng.choice(SEARCH_WORDS)})

    def view_product(self, product=None):
        product = product or self.rng.choice(self.products)
        self.think(2, 15)
        self.add("PRODUCT_CLICK", product["product_id"])
        self.visit(f"/product/{product['product_id']}")
        self.add("PRODUCT_VIEW", product["product_id"], {"category": product["category"], "price": product["price"]})
        self.viewed.append(product)

    def compare_products(self, count):
        category = self.rng.choice(self.products)["category"]
        choices = [product for product in self.products if product["category"] == category]
        for _ in range(count):
            self.view_product(self.rng.choice(choices))

    def add_to_cart(self):
        in_stock = [product for product in self.viewed if product["stock"] > 0]
        if not in_stock:
            self.view_product(self.rng.choice([product for product in self.products if product["stock"] > 0]))
            in_stock = [self.viewed[-1]]

        product = self.rng.choice(in_stock)
        quantity = self.cart.get(product["product_id"], (product, 0))[1] + self.rng.choice([1, 1, 1, 2])
        self.cart[product["product_id"]] = (product, min(quantity, 10))
        self.think(3, 20)
        self.add("ADD_TO_CART", product["product_id"], {"quantity": self.cart[product["product_id"]][1], **self.cart_totals()})

    def remove_from_cart(self):
        if not self.cart:
            return
        product_id = self.rng.choice(list(self.cart))
        del self.cart[product_id]
        self.wait(3, 20)
        self.add("REMOVE_FROM_CART", product_id, {"quantity": 0, **self.cart_totals()})

    def idle(self):
        self.wait(IDLE_THRESHOLD_SECONDS, IDLE_THRESHOLD_SECONDS)
        self.add("IDLE", metadata={"idle_seconds": IDLE_THRESHOLD_SECONDS})
        self.wait(0, 150)

    def open_cart(self):
        self.visit("/cart")

    def start_checkout(self):
        if not self.cart:
            self.add_to_cart()
        self.visit("/checkout")
        self.add("CHECKOUT_START", metadata=self.cart_totals())

    def exit_checkout(self):
        self.wait(5, 40)
        self.add("CHECKOUT_EXIT")
        self.visit("/cart")

    def purchase(self):
        if self.page != "/checkout":
            self.start_checkout()
        self.wait(10, 45)
        self.add("PURCHASE", metadata={**self.cart_totals(), "payment_method": self.rng.choice(PAYMENT_METHODS)})

    def leave(self):
        self.wait(5, 40)
        if self.rng.random() < EXIT_INTENT_SHARE:
            self.add("EXIT_INTENT", metadata={"signal": self.rng.choice(EXIT_SIGNALS)})
            self.wait(1, 4)
        self.add("SESSION_END")

    def finish(self, will_buy):
        if will_buy:
            if self.rng.random() < BUYER_TAB_SWITCH_SHARE:
                self.wait(5, 20)
                self.add("EXIT_INTENT", metadata={"signal": "tab_hidden"})
            self.purchase()
        else:
            self.leave()

    def buy_instead_of_leaving(self):
        self.events.pop()
        self.clock = self.events[-1]["timestamp"]
        self.page = self.events[-1]["page"]
        self.purchase()

    def leave_instead_of_buying(self, sent):
        del self.events[sent:]
        self.clock = self.events[-1]["timestamp"]
        self.page = self.events[-1]["page"]
        self.wait(2, 10)
        self.add("SESSION_END")


def window_shopper(journey, will_buy):
    rng = journey.rng
    for _ in range(rng.randint(0, 2)):
        journey.search()
    for _ in range(rng.randint(2, 6)):
        journey.view_product()
    if rng.random() < 0.4:
        journey.idle()
    if will_buy:
        journey.add_to_cart()
    journey.finish(will_buy)


def focused_buyer(journey, will_buy):
    rng = journey.rng
    journey.search()
    for _ in range(rng.randint(1, 3)):
        journey.view_product()
    for _ in range(rng.randint(1, 2)):
        journey.add_to_cart()
    journey.open_cart()
    if not will_buy:
        journey.start_checkout()
        if rng.random() < 0.6:
            journey.idle()
        journey.exit_checkout()
    journey.finish(will_buy)


def comparer(journey, will_buy):
    rng = journey.rng
    for _ in range(rng.randint(1, 3)):
        journey.search()
    journey.compare_products(rng.randint(6, 14))
    for _ in range(rng.randint(1, 3)):
        journey.add_to_cart()
    for _ in range(rng.randint(0, 2)):
        journey.remove_from_cart()
    for _ in range(rng.randint(1, 2)):
        journey.idle()
    journey.open_cart()
    journey.finish(will_buy)


def cart_abandoner(journey, will_buy):
    rng = journey.rng
    for _ in range(rng.randint(2, 5)):
        journey.view_product()
    for _ in range(rng.randint(1, 3)):
        journey.add_to_cart()
    for _ in range(rng.randint(1, 3)):
        journey.idle()
    if rng.random() < 0.4:
        journey.remove_from_cart()
    journey.open_cart()
    journey.finish(will_buy)


def checkout_hesitator(journey, will_buy):
    rng = journey.rng
    for _ in range(rng.randint(2, 4)):
        journey.view_product()
    for _ in range(rng.randint(1, 3)):
        journey.add_to_cart()
    journey.open_cart()
    journey.start_checkout()
    journey.wait(60, 200)
    for _ in range(rng.randint(1, 2)):
        journey.idle()
    if not will_buy or rng.random() < 0.3:
        journey.exit_checkout()
        if will_buy or rng.random() < 0.3:
            journey.start_checkout()
    journey.finish(will_buy)


PERSONAS = {
    "window_shopper": {
        "share": 0.30, "purchase_probability": 0.03, "behave": window_shopper, "annoyance": 0.0,
        "default_response": (0.15, 0.02),
        "responses": {
            "RECOMMENDATION": (0.30, 0.05), "SOCIAL_PROOF": (0.25, 0.06), "CHEAPER_ALTERNATIVE": (0.30, 0.08),
            "COUPON": (0.35, 0.10), "LOW_STOCK": (0.20, 0.04),
        },
    },
    "focused_buyer": {
        "share": 0.20, "purchase_probability": 0.85, "behave": focused_buyer, "annoyance": 0.05,
        "default_response": (0.20, 0.05),
        "responses": {
            "DELIVERY_ESTIMATE": (0.40, 0.15), "SHIPPING_INFO": (0.35, 0.10), "TRUST": (0.30, 0.10),
        },
    },
    "comparer": {
        "share": 0.20, "purchase_probability": 0.45, "behave": comparer, "annoyance": 0.02,
        "default_response": (0.30, 0.08),
        "responses": {
            "ASSISTANCE": (0.50, 0.25), "CHEAPER_ALTERNATIVE": (0.45, 0.30), "SOCIAL_PROOF": (0.40, 0.15),
            "LOW_STOCK": (0.35, 0.15), "RECOMMENDATION": (0.35, 0.10),
        },
    },
    "cart_abandoner": {
        "share": 0.15, "purchase_probability": 0.15, "behave": cart_abandoner, "annoyance": 0.0,
        "default_response": (0.25, 0.06),
        "responses": {
            "FREE_SHIPPING_PROGRESS": (0.55, 0.35), "COUPON": (0.60, 0.40), "REMINDER": (0.35, 0.12),
            "SAVE_CART": (0.40, 0.08), "TRUST": (0.30, 0.10), "PAY_LATER": (0.30, 0.15),
        },
    },
    "checkout_hesitator": {
        "share": 0.15, "purchase_probability": 0.30, "behave": checkout_hesitator, "annoyance": 0.0,
        "default_response": (0.30, 0.08),
        "responses": {
            "HELP_CHAT": (0.60, 0.35), "TRUST": (0.50, 0.30), "DELIVERY_ESTIMATE": (0.45, 0.25),
            "PAY_LATER": (0.40, 0.20), "COUPON": (0.45, 0.20), "ASSISTANCE": (0.40, 0.15),
        },
    },
}


def response(persona, intervention_type):
    settings = PERSONAS[persona]
    return settings["responses"].get(intervention_type, settings["default_response"])


def plan_session(products, rng, real_gaps=None):
    names = list(PERSONAS)
    persona = rng.choices(names, weights=[PERSONAS[name]["share"] for name in names])[0]
    will_buy = rng.random() < PERSONAS[persona]["purchase_probability"]

    journey = Journey(products, rng, real_gaps)
    journey.start()
    PERSONAS[persona]["behave"](journey, will_buy)
    return persona, will_buy, journey
