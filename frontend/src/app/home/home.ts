import { Component, inject } from '@angular/core';
import { ConfigHomeService } from './home-service';

@Component({
  imports: [],
  selector: 'app-home',
  styleUrl: './home.scss',
  templateUrl: './home.html',
})
export class Home {
  private response = inject(ConfigHomeService)

  mensagem = this.response.getDefaultMessage();
}
