package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// cmdHashPassword lê a senha da clínica pela entrada padrão e imprime o
// hash bcrypt para pôr em CLINICA_SENHA_HASH.
//
//	echo -n 'senha' | servidor-upload gerar-senha
func cmdHashPassword() {
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	pass := strings.TrimRight(line, "\r\n")
	if (err != nil && pass == "") || len(pass) < 10 {
		fmt.Fprintln(os.Stderr, "passe a senha (10 caracteres ou mais) pela entrada padrão")
		os.Exit(1)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pass), 12)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(string(hash))
}

// cmdNewKey gera a chave de acesso do OdontoArch. A chave vai em
// Configurações do OdontoArch; só o SHA-256 dela fica no servidor.
func cmdNewKey() {
	key := randomHex(32)
	fmt.Println("Chave (cole em Configurações > Upload remoto no OdontoArch):")
	fmt.Println(key)
	fmt.Println()
	fmt.Println("ODONTOARCH_CHAVE_SHA256 (vai no .env do servidor):")
	fmt.Println(sha256Hex(key))
}
