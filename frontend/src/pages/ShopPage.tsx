import {useCallback, useEffect, useMemo, useState} from 'react';
import {FontAwesomeIcon} from '@fortawesome/react-fontawesome';
import {faArrowUpRightFromSquare, faBoxOpen, faCartShopping, faHeadset, faRotate, faStore, faTriangleExclamation} from '@fortawesome/free-solid-svg-icons';
import {GetShopCatalog} from '../../wailsjs/go/main/App';
import {domain} from '../../wailsjs/go/models';
import {Modal} from '../components/Modal';
import {openExternal} from '../lib/externalLinks';
import {telegramBotURL, telegramProductURL} from '../lib/telegramLinks';
import './ShopPage.css';

const rupiah = new Intl.NumberFormat('id-ID', {style: 'currency', currency: 'IDR', maximumFractionDigits: 0});

const cleanError = (error: unknown): string => {
  const message = error instanceof Error ? error.message : String(error || '');
  return message.replace(/^Error:\s*/i, '').trim() || 'The Zal Digital catalog could not be loaded.';
};

function purchaseLabel(product: domain.ShopProduct, ready: boolean, botUsername: string): string {
  if (!product.inStock) return 'Out of stock';
  if (!ready || !botUsername) return 'Temporarily unavailable';
  return 'Buy on Telegram';
}

export function ShopPage() {
  const [catalog, setCatalog] = useState<domain.ShopCatalog | null>(null);
  const [selected, setSelected] = useState<domain.ShopProduct | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState('');

  const load = useCallback(async (force: boolean) => {
    if (force) setRefreshing(true);
    else setLoading(true);
    try {
      const next = await GetShopCatalog(force);
      setCatalog(next);
      setError('');
    } catch (reason) {
      setError(cleanError(reason));
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    void load(false);
  }, [load]);

  const availableCount = useMemo(() => catalog?.products.filter((product) => product.inStock).length ?? 0, [catalog]);
  const supportURL = telegramBotURL(catalog?.botUsername ?? '');
  const canBuy = (product: domain.ShopProduct) => Boolean(product.inStock && catalog?.paymentsReady && catalog.botUsername && telegramProductURL(catalog.botUsername, product.id));
  const buy = (product: domain.ShopProduct) => {
    if (!catalog) return;
    const url = telegramProductURL(catalog.botUsername, product.id);
    if (url && canBuy(product)) openExternal(url);
  };
  const openStoreSupport = () => {
    if (supportURL) openExternal(supportURL);
  };

  return (
    <div className="shop-page">
      <header className="shop-heading modern-reveal">
        <div>
          <span className="page-kicker">ZAL DIGITAL</span>
          <h1>Shop</h1>
          <p>Explore digital products for interactive streams, then continue your purchase through the official Zal Digital Telegram bot.</p>
        </div>
        <div className="shop-heading-actions">
          <button className="shop-support-button" disabled={!supportURL} onClick={openStoreSupport} title={supportURL ? 'Open the official Zal Digital Telegram bot' : 'Store Support is temporarily unavailable'} type="button">
            <FontAwesomeIcon icon={faHeadset}/>Store Support<FontAwesomeIcon className="shop-external-icon" icon={faArrowUpRightFromSquare}/>
          </button>
          <button className="shop-refresh-button" disabled={loading || refreshing} onClick={() => void load(true)} type="button">
            <FontAwesomeIcon className={refreshing ? 'spin' : ''} icon={faRotate}/>{refreshing ? 'Refreshing...' : 'Refresh catalog'}
          </button>
        </div>
      </header>

      {catalog && !loading && <section className="shop-summary modern-reveal delay-one">
        <span><FontAwesomeIcon icon={faStore}/><span><small>ACTIVE PRODUCTS</small><strong>{catalog.products.length}</strong></span></span>
        <span><FontAwesomeIcon icon={faBoxOpen}/><span><small>AVAILABLE NOW</small><strong>{availableCount}</strong></span></span>
        <span><FontAwesomeIcon icon={faCartShopping}/><span><small>CHECKOUT</small><strong>{catalog.paymentsReady && catalog.botUsername ? `@${catalog.botUsername}` : 'Unavailable'}</strong></span></span>
      </section>}

      {loading && !catalog ? <div className="shop-product-grid shop-loading-grid" aria-label="Loading products">
        {[0, 1, 2, 3, 4, 5].map((item) => <div className="shop-product-card shop-skeleton" key={item}/>) }
      </div> : null}

      {!loading && error && !catalog ? <section className="shop-state-card error modern-reveal">
        <FontAwesomeIcon icon={faTriangleExclamation}/><div><h2>Catalog unavailable</h2><p>{error}</p></div><button onClick={() => void load(true)} type="button">Try again</button>
      </section> : null}

      {catalog && error ? <div className="shop-inline-warning"><FontAwesomeIcon icon={faTriangleExclamation}/><span>{error} Showing the most recently loaded catalog.</span></div> : null}

      {catalog && !loading && catalog.products.length === 0 ? <section className="shop-state-card modern-reveal">
        <FontAwesomeIcon icon={faBoxOpen}/><div><h2>Products are being prepared</h2><p>The Zal Digital catalog does not have any active products yet.</p></div>
      </section> : null}

      {catalog?.products.length ? <section className="shop-product-grid modern-reveal delay-two">
        {catalog.products.map((product, index) => {
          const purchasable = canBuy(product);
          return <article className="shop-product-card" key={product.id}>
            <button aria-label={`View details for ${product.name}`} className="shop-card-detail-hitbox" onClick={() => setSelected(product)} type="button"/>
            <div className={`shop-product-visual visual-${index % 3}`}>
              <span className="shop-product-index">{String(index + 1).padStart(2, '0')}</span>
              <strong>{product.name.slice(0, 1).toUpperCase()}</strong>
              {product.badge && <span className="shop-product-badge">{product.badge}</span>}
            </div>
            <div className="shop-product-copy">
              <div className="shop-product-title"><span>{product.name}</span><FontAwesomeIcon icon={faArrowUpRightFromSquare}/></div>
              <p>{product.description}</p>
              <div className="shop-product-footer"><span><small>Price</small><strong>{rupiah.format(product.price)}</strong></span><button disabled={!purchasable} onClick={() => buy(product)} type="button">{purchaseLabel(product, catalog.paymentsReady, catalog.botUsername)}{purchasable && <FontAwesomeIcon icon={faArrowUpRightFromSquare}/>}</button></div>
            </div>
          </article>;
        })}
      </section> : null}

      {selected && catalog ? <ShopProductModal botUsername={catalog.botUsername} paymentsReady={catalog.paymentsReady} product={selected} onBuy={() => buy(selected)} onClose={() => setSelected(null)} onSupport={openStoreSupport}/> : null}
    </div>
  );
}

function ShopProductModal({product, botUsername, paymentsReady, onBuy, onClose, onSupport}: {product: domain.ShopProduct; botUsername: string; paymentsReady: boolean; onBuy: () => void; onClose: () => void; onSupport: () => void}) {
  const purchasable = Boolean(product.inStock && paymentsReady && telegramProductURL(botUsername, product.id));
  const supportAvailable = Boolean(telegramBotURL(botUsername));
  const footer = <><button className="modal-button muted" onClick={onClose} type="button">Close</button><button className="modal-button shop-modal-support" disabled={!supportAvailable} onClick={onSupport} type="button"><FontAwesomeIcon icon={faHeadset}/>Store Support</button><button className="modal-button save shop-modal-buy" disabled={!purchasable} onClick={onBuy} type="button">{purchaseLabel(product, paymentsReady, botUsername)}{purchasable && <FontAwesomeIcon icon={faArrowUpRightFromSquare}/>}</button></>;
  return <Modal className="shop-product-modal" footer={footer} onClose={onClose} title="Product details">
    <div className="shop-modal-hero"><span>{product.name.slice(0, 1).toUpperCase()}</span><div><small>{product.badge || 'DIGITAL PRODUCT'}</small><h2>{product.name}</h2><em className={product.inStock ? 'available' : ''}>{product.inStock ? 'Available' : 'Out of stock'}</em></div></div>
    <div className="shop-modal-content"><div className="shop-modal-price"><span><small>Price</small><strong>{rupiah.format(product.price)}</strong></span><span><small>Telegram bot</small><strong>{botUsername ? `@${botUsername}` : 'Unavailable'}</strong></span></div><p>{product.description}</p><div className="shop-telegram-note"><FontAwesomeIcon icon={faCartShopping}/><span><strong>Checkout and Store Support continue in the Telegram bot</strong><small>Use Buy on Telegram to order this product, or Store Support if you need help first.</small></span></div></div>
  </Modal>;
}
