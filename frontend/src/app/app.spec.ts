import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { App, Cart } from './app';
describe('Mejora', () => {
 beforeEach(() => { localStorage.removeItem('mejora-cart'); TestBed.configureTestingModule({imports:[App], providers:[provideRouter([])]}); });
 it('renders navigation', async () => { const fixture=TestBed.createComponent(App); await fixture.whenStable(); expect((fixture.nativeElement as HTMLElement).textContent).toContain('Digital Menu'); });
 it('combines identical cart lines and limits quantity', () => { const cart=TestBed.inject(Cart); const item={id:'1',categoryId:'2',categoryName:'Food',name:'Dish',slug:'dish',description:null,basePrice:'15000.00',imageUrl:null,isFeatured:false}; const variant={id:'v',name:'Large',additionalPrice:'5000.00'}; cart.add(item,variant,15,' less ice '); cart.add(item,variant,10,'less ice'); expect(cart.lines().length).toBe(1); expect(cart.lines()[0].quantity).toBe(20); expect(cart.total()).toBe(400000); });
});

