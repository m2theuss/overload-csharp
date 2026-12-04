import { Component, inject, OnInit } from '@angular/core';
import { ConfigHomeService } from './home-service';
import { AuthService } from '../core/auth-service';

@Component({
  imports: [],
  selector: 'app-home',
  styleUrl: './home.scss',
  templateUrl: './home.html',
})
export class Home implements OnInit {
  private response = inject(ConfigHomeService)
  private log = inject(AuthService)
  mensagem = this.response.getDefaultMessage();
  ngOnInit(): void {
    console.log("vai tomarnod na xt")
    console.log(this.log.login());
  }
}
