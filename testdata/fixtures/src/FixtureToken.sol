// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

interface IV2Factory {
    function createPair(address a, address b) external returns (address);
}

/// @notice Test fixture for Smithy's fork tests: a plain ERC-20 whose transfers go through one
/// hook, `_move`, that the trap tokens override. Only ever deployed on a local Anvil fork.
abstract contract FixtureToken {
    string public name;
    string public symbol;
    uint8 public constant decimals = 18;
    uint256 public totalSupply;
    address public owner;
    /// @dev The pool trades go through: the V2 pair made at deploy, or a V3 pool set later.
    address public pair;

    mapping(address => uint256) public balanceOf;
    mapping(address => mapping(address => uint256)) public allowance;

    event Transfer(address indexed from, address indexed to, uint256 value);
    event Approval(address indexed owner, address indexed spender, uint256 value);

    error NotOwner();

    constructor(string memory name_, string memory symbol_, address factory, address wrapped) {
        name = name_;
        symbol = symbol_;
        owner = msg.sender;
        pair = IV2Factory(factory).createPair(address(this), wrapped);
        totalSupply = 1_000_000_000 ether;
        balanceOf[msg.sender] = totalSupply;
        emit Transfer(address(0), msg.sender, totalSupply);
    }

    modifier onlyOwner() {
        if (msg.sender != owner) revert NotOwner();
        _;
    }

    /// @dev Points the buy and sell checks at another pool, such as a V3 pool made after deploy.
    function setPair(address pool) external onlyOwner {
        pair = pool;
    }

    function approve(address spender, uint256 value) external returns (bool) {
        allowance[msg.sender][spender] = value;
        emit Approval(msg.sender, spender, value);
        return true;
    }

    function transfer(address to, uint256 value) external returns (bool) {
        _move(msg.sender, to, value);
        return true;
    }

    function transferFrom(address from, address to, uint256 value) external returns (bool) {
        uint256 allowed = allowance[from][msg.sender];
        if (allowed != type(uint256).max) {
            require(allowed >= value, "allowance too low");
            allowance[from][msg.sender] = allowed - value;
        }
        _move(from, to, value);
        return true;
    }

    /// @dev The trap tokens override this and call `_send` for what actually moves.
    function _move(address from, address to, uint256 value) internal virtual {
        _send(from, to, value);
    }

    function _send(address from, address to, uint256 value) internal {
        require(balanceOf[from] >= value, "balance too low");
        balanceOf[from] -= value;
        balanceOf[to] += value;
        emit Transfer(from, to, value);
    }

    /// @dev Trades are moves to or from the pair that do not involve the owner (who adds liquidity).
    function _isBuy(address from, address to) internal view returns (bool) {
        return from == pair && to != owner;
    }

    function _isSell(address from, address to) internal view returns (bool) {
        return to == pair && from != owner;
    }
}
